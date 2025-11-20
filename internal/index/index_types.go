package index

import "math"

// Index is an interface with Add + Search + TfIdf
type Index interface {
	Add(doc string, words []string)
	Search(term string) map[string]int
	TfIdf(query string) []ScoredDoc
}

// TF-IDF result
type ScoredDoc struct {
	Doc   string
	Title string
	Score float64
}

// Sorting helper
type byScore []ScoredDoc

func (docs byScore) Len() int {
	return len(docs)
}

func (docs byScore) Swap(i, j int) {
	docs[i], docs[j] = docs[j], docs[i]
}

func (docs byScore) Less(i, j int) bool {
	if math.Abs(docs[i].Score-docs[j].Score) < 0.00001 {
		return docs[i].Doc > docs[j].Doc
	}
	return docs[i].Score > docs[j].Score
}
