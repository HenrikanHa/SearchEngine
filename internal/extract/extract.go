package extract

import (
	"bytes"
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

// Extract returns words and hrefs
func Extract(body []byte) ([]string, []string) {
	words, hrefs, _ := ExtractWithTitle(body)
	return words, hrefs
}

// ExtractWithTitle returns words, hrefs, and <title>
func ExtractWithTitle(body []byte) ([]string, []string, string) {
	// Turn the []byte HTML into a tree of nodes
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, nil, ""
	}
	var words []string
	var hrefs []string
	var title string
	dashSplit := strings.NewReplacer(
		"—", " ",
		"-", " ",
	)

	// Function to walk through nodes
	var walk func(*html.Node)
	walk = func(curNode *html.Node) {
		if curNode == nil {
			return
		}
		// If this is an element node (<p>, <a>, etc.)
		if curNode.Type == html.ElementNode {
			if curNode.Data == "title" && curNode.FirstChild != nil {
				title = strings.TrimSpace(curNode.FirstChild.Data)
			}
			switch curNode.Data {
			// Skip script, style, head
			case "script", "style", "head":
				if curNode.Data != "head" || title != "" {
					walk(curNode.NextSibling)
					return
				}
			// If this is an <a> tag, look for href attribute
			case "a":
				// Go through all attributes of <a>
				for _, attr := range curNode.Attr {
					if attr.Key == "href" && attr.Val != "" {
						hrefs = append(hrefs, attr.Val)
						break
					}
				}
			}
		}

		// Collect visible text
		if curNode.Type == html.TextNode {
			text := strings.TrimSpace(curNode.Data)
			if text != "" {
				text = dashSplit.Replace(text)
				// Split text into words by spaces
				for _, word := range strings.Fields(text) {
					// Remove punctuation at the start and end
					word = trimPunct(word)
					if word != "" {
						words = append(words, word)
					}
				}
			}
		}
		// Visit child then sibling
		walk(curNode.FirstChild)
		walk(curNode.NextSibling)
	}
	// Start walking the tree from the root node
	walk(doc)
	return words, hrefs, title
}

// trimPunct removes punctuation marks from the start and end of a string
func trimPunct(s string) string {
	return strings.TrimFunc(s, unicode.IsPunct)
}
