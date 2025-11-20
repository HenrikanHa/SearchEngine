package search

import (
	"log"

	"github.com/kljensen/snowball"
)

// Stem returns the English stem of the given word using the Snowball
func Stem(word string) string {
	stemmed, err := snowball.Stem(word, "english", true)
	if err != nil {
		log.Printf("snowball stem error on %q: %v", word, err)
		return word
	}
	return stemmed
}
