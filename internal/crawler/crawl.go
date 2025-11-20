package crawler

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"path"
	"strings"

	"search-engine/internal/search"
)

// Merge base and href into a full URL
func CleanHref(base, href string) (string, error) {
	href = strings.TrimSpace(href)
	// Try to read base as a URL
	baseURL, err := url.Parse(base)
	if err != nil {
		// If base is not valid, just return empty string and error
		return "", err
	}
	// Try to read href as a URL
	hrefURL, err := url.Parse(href)
	if err != nil {
		// If href is not valid, just return empty string and error
		return "", err
	}
	// Join href with base
	resolvedURL := baseURL.ResolveReference(hrefURL)
	// Normalize the path
	resolvedURL.Path = path.Clean(resolvedURL.Path)
	// Turn the URL back into text and return
	return resolvedURL.String(), nil
}

// Retrieves the content of the given URL and returns it as bytes
func Download(url string) ([]byte, error) {
	if err := search.CheckAndWait(url); err != nil {
		if err == search.ErrBlocked {
			// Disallowed by robots.txt, skip quietly
			return nil, fmt.Errorf("blocked by robots.txt: %w", err)
		}
		return nil, err
	}
	// Send a GET request to the URL
	resp, err := http.Get(url)
	// If request fails, return the error
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", url, err)
	}
	defer resp.Body.Close()
	// Check that the server replied with 200 OK
	if resp.StatusCode != http.StatusOK {
		// If not OK, return an error with the status code
		return nil, fmt.Errorf("GET %s: bad status %s", url, resp.Status)
	}
	// Read the full response body into byte
	dataBody, err := io.ReadAll(resp.Body)
	// If reading fails, return the error
	if err != nil {
		return nil, fmt.Errorf("read body from %s: %w", url, err)
	}
	// Return the body and no error
	return dataBody, nil
}

func ShouldCrawlHref(rawURL string) bool {
	const (
		maxQueryParams = 3
		maxURLLength   = 500
	)
	parsed, err := url.Parse(rawURL)
	if err != nil {
		log.Printf("Rejected: invalid URL -> %s", rawURL)
		return false
	}
	query := parsed.Query()
	// Too many query parameters
	if len(query) > maxQueryParams {
		log.Printf("Rejected: too many query parameters (%d) -> %s", len(query), rawURL)
		return false
	}
	// URL too long
	if len(rawURL) > maxURLLength {
		log.Printf("[Filter] Rejected: URL too long (%d chars) -> %s", len(rawURL), rawURL)
		return false
	}
	// Skip pagination or sorting links
	paginationKeys := []string{"page", "p", "start", "offset", "limit", "filter", "sort"}
	for _, key := range paginationKeys {
		if query.Get(key) != "" {
			log.Printf("Rejected: pagination/sorting parameter '%s' found -> %s", key, rawURL)
			return false
		}
	}
	// Skip array-style parameters
	if strings.Contains(parsed.RawQuery, "[") && strings.Contains(parsed.RawQuery, "]=") {
		log.Printf("Rejected: array-style query parameter detected -> %s", rawURL)
		return false
	}
	log.Printf("[Filter] Accepted: %s", rawURL)
	return true
}

// getHost extracts hostname from URL
func GetHost(urlStr string) string {
	u, err := url.Parse(urlStr)
	if err != nil {
		return ""
	}
	return u.Host
}
