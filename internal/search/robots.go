package search

import (
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type RobotsPolicy struct {
	delay     time.Duration
	disallows []*regexp.Regexp
}

func defaultDelay() time.Duration {
	return 100 * time.Millisecond
}

func NewPolicy() *RobotsPolicy {
	return &RobotsPolicy{
		delay:     defaultDelay(),
		disallows: nil,
	}
}

var (
	cacheMu    sync.RWMutex
	lastMu     sync.Mutex
	policyMap  = map[string]*RobotsPolicy{}
	lastVisit  = map[string]time.Time{}
	ErrBlocked = errors.New("blocked by robots.txt")
)

func GetPolicy(host string) *RobotsPolicy {
	// Check if a policy is already cached
	cacheMu.RLock()
	if existingPolicy, ok := policyMap[host]; ok {
		cacheMu.RUnlock()
		return existingPolicy
	}
	cacheMu.RUnlock()
	parsedPolicy := fetchPolicy(host)
	cacheMu.Lock()
	policyMap[host] = parsedPolicy
	cacheMu.Unlock()
	return parsedPolicy
}

func (p *RobotsPolicy) Allowed(path string) bool {
	for _, re := range p.disallows {
		if re.MatchString(path) {
			return false
		}
	}
	return true
}

func (p *RobotsPolicy) Wait(host string) {
	lastMu.Lock()
	defer lastMu.Unlock()

	now := time.Now()
	if last, ok := lastVisit[host]; ok {
		elapsed := now.Sub(last)
		if elapsed < p.delay {
			time.Sleep(p.delay - elapsed)
		}
	}
	lastVisit[host] = time.Now()
}

func CheckAndWait(rawURL string) error {
	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return err
	}

	sitePolicy := GetPolicy(parsedURL.Host)
	if !sitePolicy.Allowed(parsedURL.Path) {
		return ErrBlocked
	}

	sitePolicy.Wait(parsedURL.Host)
	return nil
}

func fetchPolicy(host string) *RobotsPolicy {
	// Create a default policy
	policy := NewPolicy()
	// Construct robots.txt URL
	robotsURL := "https://" + host + "/robots.txt"
	// Make the request
	req, err := http.NewRequest("GET", robotsURL, nil)
	if err != nil {
		return policy
	}
	// Set User-Agent
	req.Header.Set("User-Agent", "USFCrawler/1.0")
	// Create HTTP client with timeout
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			resp.Body.Close()
		}
		return policy
	}
	defer resp.Body.Close()

	active := false // only record rules under User-agent: *
	currentUA := ""
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Printf("Error reading robots.txt: %v", err)
		return policy
	}
	// Parse the robots.txt content
	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// strip inline comments
		if hashIndex := strings.Index(line, "#"); hashIndex >= 0 {
			line = strings.TrimSpace(line[:hashIndex])
			if line == "" {
				continue
			}
		}
		keyValue := strings.SplitN(line, ":", 2)
		if len(keyValue) != 2 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(keyValue[0]))
		val := strings.TrimSpace(keyValue[1])
		switch key {
		case "user-agent":
			currentUA = strings.ToLower(val)
			// Only process rules for '*' or our specific user agent
			active = (currentUA == "*" || currentUA == "usfcrawler" || currentUA == "usfcrawler/1.0")

		case "disallow":
			if !active || val == "" {
				continue
			}
			// Convert wildcards to regex patterns
			// Convert wildcards to regex patterns
			pattern := regexp.QuoteMeta(val)
			pattern = strings.ReplaceAll(pattern, `\*`, ".*")
			if !strings.HasPrefix(pattern, "^") {
				pattern = "^" + pattern
			}
			if re, err := regexp.Compile(pattern); err == nil {
				policy.disallows = append(policy.disallows, re)
			}

		case "crawl-delay":
			if !active || val == "" {
				continue
			}

			if secondsFloat, err := strconv.ParseFloat(val, 64); err == nil && secondsFloat >= 0 {
				d := time.Duration(secondsFloat * float64(time.Second))
				if d > policy.delay {
					policy.delay = d
				}
				continue
			}

			if durationVal, err := time.ParseDuration(val); err == nil && durationVal >= 0 {
				if durationVal > policy.delay {
					policy.delay = durationVal
				}
			}
		}
	}
	return policy
}
