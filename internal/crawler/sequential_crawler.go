package crawler

import (
	"log"
	"sync"
	"time"

	"search-engine/internal/extract"
	"search-engine/internal/index"
)

// CrawlTask represents a URL to crawl with its depth
type CrawlTask struct {
	URL   string
	Depth int
}

// SequentialCrawler implements concurrent web crawling with a queue
type SequentialCrawler struct {
	index       index.Index
	concurrency int
	// Queue management
	urlQueue []CrawlTask
	queueMu  sync.Mutex
	// Visited tracking
	visited   map[string]bool
	visitedMu sync.Mutex
	// Worker coordination
	wg         sync.WaitGroup
	processing int
	processMu  sync.Mutex
	// Crawling limits
	maxDepth int
}

// NewSequentialCrawler creates a new sequential crawler
func NewSequentialCrawler(idx index.Index, concurrency int) *SequentialCrawler {
	return &SequentialCrawler{
		index:       idx,
		concurrency: concurrency,
		urlQueue:    make([]CrawlTask, 0),
		visited:     make(map[string]bool),
		maxDepth:    20,
	}
}

// Begin starts the crawler with the seed URL
func (c *SequentialCrawler) Begin(seedURL string) {
	// Add seed URL to queue
	c.queueMu.Lock()
	c.urlQueue = append(c.urlQueue, CrawlTask{
		URL:   seedURL,
		Depth: 0,
	})
	c.queueMu.Unlock()
	// Start workers
	for i := 0; i < c.concurrency; i++ {
		c.wg.Add(1)
		go c.worker(i)
	}
	// Start status monitoring
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		c.monitor()
	}()

	log.Println("Sequential crawler started...")
}

// worker processes URLs from the queue
func (c *SequentialCrawler) worker(id int) {
	defer c.wg.Done()
	for {
		// Get next task
		task := c.dequeue()
		if task == nil {
			// Check if we should exit
			c.queueMu.Lock()
			c.processMu.Lock()
			shouldExit := c.processing == 0 && len(c.urlQueue) == 0
			c.processMu.Unlock()
			c.queueMu.Unlock()
			if shouldExit {
				break
			}
			continue
		}
		// Skip if should not crawl
		if !ShouldCrawlHref(task.URL) {
			continue
		}
		// Mark as processing
		c.processMu.Lock()
		c.processing++
		c.processMu.Unlock()
		// Process the URL
		log.Printf("[Worker %d] Processing: %s (depth: %d)", id, task.URL, task.Depth)
		c.crawl(task)
		// Mark as done processing
		c.processMu.Lock()
		c.processing--
		c.processMu.Unlock()
	}
}

// dequeue gets the next task from the queue
func (c *SequentialCrawler) dequeue() *CrawlTask {
	c.queueMu.Lock()
	defer c.queueMu.Unlock()
	if len(c.urlQueue) == 0 {
		return nil
	}
	// Find first unvisited task
	for i, task := range c.urlQueue {
		c.visitedMu.Lock()
		visited := c.visited[task.URL]
		if !visited {
			c.visited[task.URL] = true
			c.visitedMu.Unlock()
			// Remove task from queue
			c.urlQueue = append(c.urlQueue[:i], c.urlQueue[i+1:]...)
			return &task
		}
		c.visitedMu.Unlock()
	}
	// All remaining tasks are already visited so I clear them
	c.urlQueue = c.urlQueue[:0]
	return nil
}

// crawl downloads and processes a URL
func (c *SequentialCrawler) crawl(task *CrawlTask) {
	// Check depth limit
	if task.Depth > c.maxDepth {
		return
	}
	// Download
	body, err := Download(task.URL)
	if err != nil {
		log.Printf("[Crawler] Failed to download %s: %v", task.URL, err)
		return
	}
	// Extract
	words, hrefs, title := extract.ExtractWithTitle(body)
	// Index
	c.index.Add(task.URL, words)
	// Update title
	if title != "" {
		if dbIdx, ok := c.index.(*index.DBIndex); ok {
			if err := dbIdx.UpdateTitle(task.URL, title); err != nil {
				log.Printf("[Crawler] Failed to update title: %v", err)
			}
		}
	}
	// Process links
	c.processLinks(task.URL, hrefs, task.Depth+1)
}

// processLinks handles discovered links
func (c *SequentialCrawler) processLinks(baseURL string, links []string, depth int) {
	baseHost := GetHost(baseURL)
	if baseHost == "" {
		return
	}

	newTasks := make([]CrawlTask, 0)

	for _, link := range links {
		fullURL, err := CleanHref(baseURL, link)
		if err != nil {
			continue
		}
		// Check host
		if GetHost(fullURL) != baseHost {
			continue
		}
		// Check if should crawl
		if !ShouldCrawlHref(fullURL) {
			continue
		}
		// Check if visited
		c.visitedMu.Lock()
		visited := c.visited[fullURL]
		c.visitedMu.Unlock()

		if !visited {
			newTasks = append(newTasks, CrawlTask{URL: fullURL, Depth: depth})
		}
	}
	// Add to queue
	if len(newTasks) > 0 {
		c.queueMu.Lock()
		c.urlQueue = append(c.urlQueue, newTasks...)
		c.queueMu.Unlock()
		log.Printf("[Crawler] Added %d new URLs at depth %d", len(newTasks), depth)
	}
}

// monitor logs crawler status periodically
// It exits when all workers have finished (when queue is empty and nothing is processing)
func (c *SequentialCrawler) monitor() {
	// Monitor status every 10 seconds
	for {
		time.Sleep(10 * time.Second)

		c.queueMu.Lock()
		queueSize := len(c.urlQueue)
		c.queueMu.Unlock()

		c.visitedMu.Lock()
		visitedCount := len(c.visited)
		c.visitedMu.Unlock()

		c.processMu.Lock()
		processing := c.processing
		c.processMu.Unlock()

		log.Printf("[Crawler] Queue=%d, Visited=%d, Processing=%d",
			queueSize, visitedCount, processing)

		// Exit if all work is done, no queue, nothing processing
		if queueSize == 0 && processing == 0 {
			log.Printf("[Crawler] All work completed, monitor exiting")
			return
		}
	}
}
