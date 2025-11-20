package search

import (
	"unicode"
)

// NormalizeWord cleans a word and returns its stem
func NormalizeWord(word string) string {
	// An empty list of runes for word
	cleaned := make([]rune, 0, len(word))
	// Look at each rune in the word
	for _, char := range word {
		// Keep letters, numbers, and apostrophes
		if unicode.IsLetter(char) || unicode.IsDigit(char) || char == '\'' {
			// Add the rune
			cleaned = append(cleaned, char)
		}
	}
	// If we kept nothing
	if len(cleaned) == 0 {
		// return an empty string
		return ""
	}
	// Join kept runes, stem the word, and return it
	return Stem(string(cleaned))
}
