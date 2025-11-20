package search

import (
	"log"
	"os"
	"strings"
)

// LoadStopwords reads stopwords from a file
// and returns them as a set
func LoadStopwords(path string) map[string]struct{} {
	// Read the whole file
	data, err := os.ReadFile(path)
	// If reading fails
	if err != nil {
		// Stop the program and print the error
		log.Fatalf("error loading stopwords: %v", err)
	}
	// An empty map to hold stopwords
	stop := make(map[string]struct{})
	// Split file content into lines
	lines := strings.Split(string(data), "\n")
	// Go through each line in the file
	for _, line := range lines {
		// Remove extra spaces around the word
		word := strings.TrimSpace(line)
		// Skip empty lines
		if word == "" {
			continue
		}
		// Make word lowercase
		word = strings.ToLower(word)
		// Apply stemming
		word = Stem(word)
		// Save the word into the map
		stop[word] = struct{}{}
	}
	// Return the map of stopwords
	return stop
}
