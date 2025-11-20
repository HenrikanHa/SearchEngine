package index

import (
	"database/sql"
	"log"
	"math"
	"sort"
	"strings"

	"search-engine/internal/search"

	_ "github.com/mattn/go-sqlite3"
)

// DBIndex stores the SQLite connection and the stopword set
type DBIndex struct {
	db   *sql.DB
	stop map[string]struct{}
}

// NewDBIndex opens the SQLite DB, turns on foreign keys, creates tables if needed
func NewDBIndex(stopwordsPath string, dbPath string) (*DBIndex, error) {
	// Open the SQLite database file at dbPath
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, err
	}
	// Enable foreign keys
	if _, err := db.Exec(`PRAGMA foreign_keys=ON;`); err != nil {
		_ = db.Close()
		return nil, err
	}
	// Setup schema
	schema := `
	CREATE TABLE IF NOT EXISTS pages (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		url TEXT NOT NULL UNIQUE, 
		title TEXT,
		snippet TEXT,
		crawled_at TEXT
	);
	CREATE TABLE IF NOT EXISTS terms (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		term TEXT NOT NULL UNIQUE
	);
	CREATE TABLE IF NOT EXISTS inverted_index (
		term_id INTEGER NOT NULL,
		page_id INTEGER NOT NULL,
		frequency INTEGER NOT NULL,
		PRIMARY KEY (term_id, page_id),
		FOREIGN KEY (term_id) REFERENCES terms(id),
		FOREIGN KEY (page_id) REFERENCES pages(id)
	);
	`
	// Execute the schema creation SQL
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, err
	}
	// Build and return the DBIndex with loaded stopwords
	return &DBIndex{
		db:   db,
		stop: search.LoadStopwords(stopwordsPath),
	}, nil
}

// Add adds one document to the index: normalizes & stems tokens,
// skips stopwords, creates page/term rows if needed, and
// updates term counts and document length within a transaction
func (ix *DBIndex) Add(doc string, words []string) {
	filtered := make([]string, 0, len(words))
	// Look at each word from this document
	for _, raw := range words {
		// Clean + lowercase + stem the word
		term := search.NormalizeWord(raw)
		if term == "" {
			continue
		}
		// If it is a stopword
		if _, isStop := ix.stop[term]; isStop {
			continue
		}
		filtered = append(filtered, term)
	}
	// If filtered is empty
	if len(filtered) == 0 {
		// Insert the page even if it has no indexable terms, so it still counted in pages
		if _, err := ix.db.Exec(`INSERT OR IGNORE INTO pages(url) VALUES (?)`, doc); err != nil {
			log.Printf("[DBIndex] Failed to insert empty page url=%s: %v", doc, err)
		}
		return
	}
	// Start a new transaction to group all inserts/updates together
	tx, err := ix.db.Begin()
	if err != nil {
		log.Printf("[DBIndex] Failed to begin transaction: %v", err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	// Insert the page into the pages table if it doesn't already exist
	if _, err := tx.Exec(`INSERT OR IGNORE INTO pages(url) VALUES (?)`, doc); err != nil {
		log.Printf("[DBIndex] Failed to insert page url=%s: %v", doc, err)
		return
	}
	// Look up the numeric page ID for this URL so we can use it in joins
	var pageID int64
	if err := tx.QueryRow(`SELECT id FROM pages WHERE url=?`, doc).Scan(&pageID); err != nil {
		log.Printf("[DBIndex] Failed to fetch pageID for url=%s: %v", doc, err)
		return
	}
	// For each term: ensure the term exists, update the inverted index, and increment the document length
	for _, term := range filtered {
		// Insert term if not exists
		if _, err := tx.Exec(`INSERT OR IGNORE INTO terms(term) VALUES (?)`, term); err != nil {
			log.Printf("[DBIndex] Failed to insert term=%s: %v", term, err)
			return
		}
		// Get term ID
		var termID int64
		if err := tx.QueryRow(`SELECT id FROM terms WHERE term=?`, term).Scan(&termID); err != nil {
			log.Printf("[DBIndex] Failed to fetch termID for term=%s: %v", term, err)
			return
		}
		// Insert or update inverted index
		if _, err := tx.Exec(`
			INSERT INTO inverted_index(term_id, page_id, frequency)
			VALUES (?, ?, 1)
			ON CONFLICT(term_id, page_id) DO UPDATE SET frequency = frequency + 1;
		`, termID, pageID); err != nil {
			log.Printf("[DBIndex] Failed to update inverted index (termID=%d, pageID=%d): %v", termID, pageID, err)
			return
		}
	}
	// Commit the transaction to apply all inserts/updates atomically
	if err := tx.Commit(); err != nil {
		log.Printf("[DBIndex] Failed to commit transaction: %v", err)
	}
}

// UpdateTitle ensures the page row exists, then sets/updates its title
func (ix *DBIndex) UpdateTitle(docURL, title string) error {
	if _, err := ix.db.Exec(`INSERT OR IGNORE INTO pages(url) VALUES (?)`, docURL); err != nil {
		return err
	}
	_, err := ix.db.Exec(`UPDATE pages SET title = ? WHERE url = ?`, title, docURL)
	return err
}

// GetDocCount returns the current document count from the database
func (ix *DBIndex) GetDocCount() int {
	var count int
	if err := ix.db.QueryRow(`SELECT COUNT(*) FROM pages`).Scan(&count); err != nil {
		log.Printf("[DBIndex] Failed to get document count: %v", err)
		return 0
	}
	return count
}

// Search returns a map[url]rawCount for a single term
// It normalizes/stems the input term, looks up its term_id,
// joins inverted_index with pages to fetch (url, frequency), and
// returns those raw term counts per URL
func (ix *DBIndex) Search(term string) map[string]int {
	// Normalize + stem the incoming term
	key := search.NormalizeWord(term)
	if key == "" {
		return map[string]int{}
	}
	// Find the numeric term ID in the terms table.
	var termID int64
	err := ix.db.QueryRow(`SELECT id FROM terms WHERE term=?`, key).Scan(&termID)
	if err == sql.ErrNoRows {
		return map[string]int{}
	}
	if err != nil {
		log.Printf("[DBIndex] Failed to fetch termID for term=%s: %v", key, err)
		return map[string]int{}
	}
	// Join inverted_index -> pages to fetch (url, frequency) for this term
	rows, err := ix.db.Query(`
		SELECT p.url, i.frequency
		FROM inverted_index i
		JOIN pages p ON p.id = i.page_id
		WHERE i.term_id = ?;`, termID)
	if err != nil {
		log.Printf("[DBIndex] Failed to query inverted index for termID=%d: %v", termID, err)
		return map[string]int{}
	}
	defer rows.Close()
	// Stream results into url -> raw term frequency
	out := make(map[string]int)
	for rows.Next() {
		var url string
		var freq int
		if err := rows.Scan(&url, &freq); err != nil {
			log.Printf("[DBIndex] Failed to scan search row: %v", err)
			continue
		}
		out[url] = freq
	}
	return out
}

// TfIdf ranks documents for a multi-word query using TF-IDF
func (ix *DBIndex) TfIdf(query string) []ScoredDoc {
	if strings.TrimSpace(query) == "" {
		return nil
	}
	// An empty list to hold kept query terms
	terms := make([]string, 0)
	// Normalize and drop stopwords; keep only valid query terms
	for _, raw := range strings.Fields(query) {
		t := search.NormalizeWord(raw)
		if t == "" {
			continue
		}
		terms = append(terms, t)
	}
	// If all terms were empty
	if len(terms) == 0 {
		return nil
	}
	// N = total number of pages (documents) in the DB
	var N int
	if err := ix.db.QueryRow(`SELECT COUNT(*) FROM pages`).Scan(&N); err != nil || N == 0 {
		return nil
	}
	// Accumulate TF-IDF scores per URL
	scores := map[string]float64{}
	titleByURL := map[string]string{}
	// For each query term
	for _, t := range terms {
		// Look up the term ID; skip if term was never indexed
		var tid int64
		if err := ix.db.QueryRow(`SELECT id FROM terms WHERE term=?`, t).Scan(&tid); err != nil {
			if err != sql.ErrNoRows {
				log.Printf("[DBIndex] Failed to fetch termID for term=%s: %v", t, err)
			}
			continue
		}
		// Compute df (number of docs containing the term); skip if none
		var df int
		if err := ix.db.QueryRow(`SELECT COUNT(*) FROM inverted_index WHERE term_id=?`, tid).Scan(&df); err != nil || df == 0 {
			continue
		}
		// invDocFreq = ln(N / (df + 1))
		idf := math.Log(float64(N) / float64(df+1))
		// Fetch term frequencies joined with document lengths
		rows, err := ix.db.Query(`
			SELECT p.url, p.title, i.frequency, sums.total_len
			FROM inverted_index i
			JOIN pages p ON p.id = i.page_id
			JOIN (
				SELECT page_id, SUM(frequency) AS total_len
				FROM inverted_index
				GROUP BY page_id
			) AS sums ON sums.page_id = i.page_id
			WHERE i.term_id = ?;`, tid)
		if err != nil {
			log.Printf("[DBIndex] Failed to query inverted index for term=%s (id=%d): %v", t, tid, err)
			continue
		}
		// For each (url, frequency, length), add TF*IDF to that URL's score
		for rows.Next() {
			var url string
			var title string
			var freq, totalLen int
			if err := rows.Scan(&url, &title, &freq, &totalLen); err != nil {
				log.Printf("[DBIndex] Failed to scan TfIdf row (url=%s, term=%s): %v", url, t, err)
				continue
			}
			if totalLen == 0 {
				continue
			}
			tf := float64(freq) / float64(totalLen)
			scores[url] += tf * idf
			if _, ok := titleByURL[url]; !ok {
				titleByURL[url] = title
			}
		}
		rows.Close()
	}
	// Turn the score map into a slice
	out := make([]ScoredDoc, 0, len(scores))
	// For each scored doc
	for doc, score := range scores {
		// Append a ScoredDoc item
		out = append(out, ScoredDoc{
			Doc:   doc,
			Title: titleByURL[doc],
			Score: score,
		})
	}
	// Sort descending
	sort.Sort(byScore(out))
	// Return ranked results
	return out
}
