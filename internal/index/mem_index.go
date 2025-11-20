package index

import (
	"math"
	"sort"
	"strings"
	"sync"

	"search-engine/internal/search"
)

// MemIndex stores all data needed to search
type MemIndex struct {
	mu            sync.RWMutex
	invertedIndex map[string]map[string]int
	numDocs       int
	docSeen       map[string]bool
	docLengths    map[string]int
	titles        map[string]string
	stop          map[string]struct{}
}

// NewMemIndex creates a new empty MemIndex and loads the stopword set from a file path
func NewMemIndex(stopwordsPath string) *MemIndex {
	return &MemIndex{
		invertedIndex: make(map[string]map[string]int),
		docSeen:       make(map[string]bool),
		docLengths:    make(map[string]int),
		titles:        make(map[string]string),
		stop:          search.LoadStopwords(stopwordsPath),
	}
}

// NewIndex keeps the original name for Project2 tests
// So old tests using NewIndex() still work
func NewIndex(stopwordsPath string) *MemIndex {
	return NewMemIndex(stopwordsPath)
}

// Add indexes one document
// It normalizes and stems each token, skips stopwords,
// and updates term counts and document length
func (ix *MemIndex) Add(doc string, words []string) {
	// Lock for writing so no one else changes the index while adding
	ix.mu.Lock()
	// Unlock when this function returns
	defer ix.mu.Unlock()
	// If we haven't counted this document yet
	if !ix.docSeen[doc] {
		// Mark it as seen
		ix.docSeen[doc] = true
		// Increase the total document count
		ix.numDocs++
	}
	// Look at each word from this document
	for _, raw := range words {
		// Clean + lowercase + stem the word
		term := search.NormalizeWord(raw)
		// If nothing
		if term == "" {
			// Skip it
			continue
		}
		// If it is a stopword
		if _, isStop := ix.stop[term]; isStop {
			// Skip it
			continue
		}
		// Get the posting row for this term: doc -> count
		row := ix.invertedIndex[term]
		// If this term hasn't been seen before
		if row == nil {
			// Create a new row
			row = make(map[string]int)
			// Store it
			ix.invertedIndex[term] = row
		}
		// Increase the count of this term
		// in this doc - term frequency
		row[doc]++
		// Increase the total number of indexed
		// tokens for this doc
		ix.docLengths[doc]++
	}
}

func (ix *MemIndex) UpdateTitle(doc string, title string) error {
	ix.mu.Lock()
	defer ix.mu.Unlock()

	ix.titles[doc] = title
	return nil
}

// Search returns a map of doc -> raw count for a single search term
func (ix *MemIndex) Search(term string) map[string]int {
	// Take a read lock so multiple readers can run at once
	ix.mu.RLock()
	// Release the lock when the function ends
	defer ix.mu.RUnlock()
	// Clean + lowercase + stem the term
	key := search.NormalizeWord(term)
	// If nothing
	if key == "" {
		// Return an empty result
		return map[string]int{}
	}
	// Look up the posting list for this term
	row := ix.invertedIndex[key]
	// If the term was never indexed
	if row == nil {
		// Return an empty result
		return map[string]int{}
	}
	// Copy the internal map so callers can't modify the index
	res := make(map[string]int, len(row))
	// For each document that contains the term
	for doc, n := range row {
		// Copy its raw count into the result
		res[doc] = n
	}
	// Return doc -> raw count
	return res
}

// TfIdf ranks documents for a multi-word query using TF-IDF
func (ix *MemIndex) TfIdf(query string) []ScoredDoc {
	// Take a read lock so multiple readers can run at once
	ix.mu.RLock()
	// Release the lock when the function ends
	defer ix.mu.RUnlock()
	// If the query is empty or no documents are indexed
	if strings.TrimSpace(query) == "" || ix.numDocs == 0 {
		// Return nothing
		return nil
	}
	// An empty list to hold kept query terms
	terms := []string{}
	// Split the query on spaces into words
	for _, raw := range strings.Fields(query) {
		// Clean + lowercase + stem
		t := search.NormalizeWord(raw)
		// If nothing
		if t == "" {
			// Skip
			continue
		}
		// Otherwise, keep the normalized term
		terms = append(terms, t)
	}
	// If all terms were empty
	if len(terms) == 0 {
		// Return nothing
		return nil
	}
	// Accumulate scores per document
	scores := make(map[string]float64)
	// For each query term
	for _, term := range terms {
		// Get its posting list (doc -> count)
		row := ix.invertedIndex[term]
		// If term not in index
		if row == nil {
			// Skip
			continue
		}
		// Number of docs containing the term
		docFreq := float64(len(row))
		// If docFreq is 0
		if docFreq == 0 {
			// Skip
			continue
		}
		// invDocFreq = ln(N / (df + 1))
		invDocFreq := math.Log(float64(ix.numDocs) / (docFreq + 1))
		// For each doc containing the term
		for doc, termCount := range row {
			// TF normalized by doc length
			tfNorm := float64(termCount) / float64(ix.docLengths[doc])
			// Add this term's contribution to the doc's score
			scores[doc] += tfNorm * invDocFreq
		}
	}
	// Turn the score map into a slice
	out := make([]ScoredDoc, 0, len(scores))
	// For each scored doc
	for doc, score := range scores {
		// Append a ScoredDoc item
		out = append(out, ScoredDoc{
			Doc:   doc,
			Title: ix.titles[doc],
			Score: score,
		})
	}
	// Sort descending
	sort.Sort(byScore(out))
	// Return ranked results
	return out
}
