package index_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"search-engine/internal/extract"
	"search-engine/internal/index"
)

type parsed struct {
	docID string
	words []string
	title string
	err   error
}

// buildIndex creates a test index using SQLite by processing files from the testdata/ directory
func buildIndex(t *testing.T) index.Index {
	t.Helper()
	// Create a temporary SQLite database for testing
	testDB := filepath.Join(t.TempDir(), "test_index.db")
	// Use relative path from project root
	stopwordsPath := filepath.Join("..", "..", "stopwords-en.txt")
	dbIdx, err := index.NewDBIndex(stopwordsPath, testDB)
	if err != nil {
		t.Fatalf("Failed to create test DB index: %v", err)
	}
	idx := index.Index(dbIdx)
	// Find all HTML files in the testdata/ directory (relative to project root)
	testdataPath := filepath.Join("..", "..", "testdata")
	var paths []string
	err = filepath.WalkDir(testdataPath, func(filePath string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(filePath))
		if ext == ".html" {
			paths = append(paths, filePath)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Failed to walk testdata directory: %v", err)
	}
	// Limit files for tests
	maxFiles := 100
	if len(paths) > maxFiles {
		paths = paths[:maxFiles]
	}
	workers := 4
	// Channels for worker coordination
	in := make(chan string, workers*4)  // Input file paths
	out := make(chan parsed, workers*4) // Output parsed documents
	var wg sync.WaitGroup
	wg.Add(workers)
	// Start worker goroutines
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			for filePath := range in {
				data, err := os.ReadFile(filePath)
				if err != nil {
					out <- parsed{err: fmt.Errorf("read %s: %w", filePath, err)}
					continue
				}
				words, _, title := extract.ExtractWithTitle(data)
				out <- parsed{docID: filepath.ToSlash(filePath), words: words, title: title}
			}
		}()
	}

	commitDone := make(chan struct{})
	go func(dbIdx *index.DBIndex) {
		defer close(commitDone)
		for doc := range out {
			if doc.err != nil {
				t.Logf("warn: %v", doc.err)
				continue
			}
			idx.Add(doc.docID, doc.words)
			if doc.title != "" {
				if err := dbIdx.UpdateTitle(doc.docID, doc.title); err != nil {
					t.Logf("warn: failed to update title for %s: %v", doc.docID, err)
				}
			}
		}
	}(dbIdx)

	go func() {
		for _, filePath := range paths {
			in <- filePath
		}
		close(in)
		wg.Wait()
		close(out)
	}()

	maxChecks := 60
	checkCount := 0

	for checkCount < maxChecks {
		select {
		case <-commitDone:
			t.Logf("Successfully indexed %d documents into SQLite database", len(paths))
			return idx
		default:
			time.Sleep(500 * time.Millisecond)
			checkCount++
		}
	}
	t.Fatalf("indexing timed out after 30 seconds")
	return idx
}

func TestTfIdf(t *testing.T) {
	idx := buildIndex(t)
	if _, ok := idx.(*index.DBIndex); !ok {
		t.Fatal("Index is not a DBIndex - SQLite is required")
	}
	results := idx.TfIdf("water")
	if len(results) == 0 {
		t.Fatalf("TfIdf(water) returned no results")
	}
	for i, r := range results {
		if r.Score <= 0 {
			t.Errorf("Result %d has invalid score: %f", i, r.Score)
		}
		if r.Doc == "" {
			t.Errorf("Result %d has empty doc", i)
		}
	}
	top := 5
	if len(results) < top {
		top = len(results)
	}
	t.Logf("\nTop %d results for query 'water':", top)
	for i := 0; i < top; i++ {
		r := results[i]
		if r.Title != "" {
			t.Logf("%2d. %s  score=%.6f  title=%q", i+1, r.Doc, r.Score, r.Title)
		} else {
			t.Logf("%2d. %s  score=%.6f", i+1, r.Doc, r.Score)
		}
	}
	multiResults := idx.TfIdf("water sea ocean")
	if len(multiResults) == 0 {
		t.Fatalf("TfIdf(multi-word query) returned no results")
	}
	t.Logf("\nMulti-word query returned %d results", len(multiResults))
}

// TestTfIdfConcurrent tests with concurrent queries
func TestTfIdfConcurrent(t *testing.T) {
	idx := buildIndex(t)
	if _, ok := idx.(*index.DBIndex); !ok {
		t.Fatal("Index is not a DBIndex - SQLite is required")
	}

	queries := []string{"water", "love", "death", "king", "night", "blood", "sea", "war", "city", "moon"}
	const repetitions = 3
	var allQueries []string
	for k := 0; k < repetitions; k++ {
		allQueries = append(allQueries, queries...)
	}

	totalQueries := len(allQueries)
	t.Logf("Running %d concurrent TF-IDF queries against SQLite database (%d queries × %d repetitions)",
		totalQueries, len(queries), repetitions)

	var wg sync.WaitGroup
	wg.Add(totalQueries)
	errCh := make(chan error, totalQueries)
	start := time.Now()
	for _, q := range allQueries {
		go func(query string) {
			defer wg.Done()
			res := idx.TfIdf(query)
			if res == nil {
				errCh <- fmt.Errorf("TfIdf(%q) returned nil slice", query)
			}
		}(q)
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	maxChecks := 150
	completed := false
	for i := 0; i < maxChecks; i++ {
		select {
		case <-done:
			completed = true
		default:
			time.Sleep(100 * time.Millisecond)
		}
		if completed {
			break
		}
	}

	if !completed {
		t.Fatalf("concurrent TfIdf calls timed out after 15 seconds")
	}
	elapsed := time.Since(start)
	t.Logf("Completed %d concurrent queries in %v", totalQueries, elapsed)
	close(errCh)
	for err := range errCh {
		t.Error(err)
	}
}
