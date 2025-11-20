package crawler

import (
	"log"
	"net/url"
	"sync"
	"time"

	"search-engine/internal/extract"
	"search-engine/internal/index"
)

// CrawlResults represents a task for the concurrent crawler
type CrawlResults struct {
	URL   string
	Title string
	Body  []byte
	Words []string
	Hrefs []string
}

type ConcurrentCrawler struct {
	index       index.Index
	concurrency int
	queueSize   int
	chURLs      chan string       // URLs to download
	chExtract   chan CrawlResults // Tasks ready for extraction
	chIndex     chan CrawlResults // Tasks ready for indexing
	done        chan struct{}     // Done channel to close other channels
	wg          sync.WaitGroup
	// Visited URLs tracking
	visitedMu sync.Mutex
	visited   map[string]bool
	// Quiescence detection
	quiescenceMu sync.Mutex
	stopped      bool
}

// NewConcurrentCrawler creates a new concurrent crawler
func NewConcurrentCrawler(idx index.Index, concurrency, queueSize int) *ConcurrentCrawler {
	return &ConcurrentCrawler{
		index:       idx,
		concurrency: concurrency,
		queueSize:   queueSize,
		chURLs:      make(chan string, queueSize),
		chExtract:   make(chan CrawlResults, queueSize),
		chIndex:     make(chan CrawlResults, queueSize),
		done:        make(chan struct{}),
		visited:     make(map[string]bool),
	}
}

// Run starts the concurrent crawler with the given seed URL
func (cc *ConcurrentCrawler) Run(seedURL string) {
	log.Printf("[ConcurrentCrawler] Starting with seed: %s", seedURL)
	// Start workers
	cc.startWorkers()
	// Start quiescence detector
	cc.wg.Add(1)
	go cc.quiescenceDetector()
	// Add the seed URL to start crawling
	cc.chURLs <- seedURL
	cc.markVisited(seedURL)
	// Wait for all goroutines to finish
	cc.wg.Wait()
	log.Printf("[ConcurrentCrawler] Crawling completed")
}

// startWorkers starts the 3 worker
func (cc *ConcurrentCrawler) startWorkers() {
	// Download workers
	for i := 0; i < cc.concurrency; i++ {
		cc.wg.Add(1)
		go cc.downloadWorker(i)
	}
	// Extract workers
	for i := 0; i < cc.concurrency; i++ {
		cc.wg.Add(1)
		go cc.extractWorker(i)
	}
	// Index workers
	for i := 0; i < cc.concurrency; i++ {
		cc.wg.Add(1)
		go cc.indexWorker(i)
	}
}

// downloadWorker ranges over chURLs channel
func (cc *ConcurrentCrawler) downloadWorker(workerID int) {
	defer cc.wg.Done()
	log.Printf("[DownloadWorker-%d] Started", workerID)
	// Range over urls channel
	for url := range cc.chURLs {
		log.Printf("[DownloadWorker-%d] Downloading: %s", workerID, url)
		body, err := Download(url)
		if err != nil {
			log.Printf("[DownloadWorker-%d] Failed to download %s: %v", workerID, url, err)
			continue
		}
		// Check done again after download
		select {
		case <-cc.done:
			log.Printf("[DownloadWorker-%d] Stopping due to done signal", workerID)
			return
		default:
		}
		// Send to extract channel
		task := CrawlResults{
			URL:  url,
			Body: body,
		}
		select {
		case cc.chExtract <- task:
			// Sent
		case <-cc.done:
			log.Printf("[DownloadWorker-%d] Stopping due to done signal", workerID)
			return
		}
	}
	log.Printf("[DownloadWorker-%d] Channel closed, exiting", workerID)
}

// extractWorker ranges over chExtract channel
func (cc *ConcurrentCrawler) extractWorker(workerID int) {
	defer cc.wg.Done()
	log.Printf("[ExtractWorker-%d] Started", workerID)
	// Range over extract channel
	for task := range cc.chExtract {
		log.Printf("[ExtractWorker-%d] Extracting from: %s", workerID, task.URL)
		// Extract words, hrefs, and title
		words, hrefs, title := extract.ExtractWithTitle(task.Body)
		task.Words = words
		task.Hrefs = hrefs
		task.Title = title
		// Check done after extraction
		select {
		case <-cc.done:
			log.Printf("[ExtractWorker-%d] Stopping due to done signal", workerID)
			return
		default:
		}
		// Process discovered URLs
		if _, err := url.Parse(task.URL); err == nil {
			for _, href := range hrefs {
				fullURL, err := CleanHref(task.URL, href)
				if err != nil {
					continue
				}
				// Check if URL should be crawled and hasn't been visited
				if ShouldCrawlHref(fullURL) && !cc.isVisited(fullURL) {
					// Check if URL is from the same host using GetHost function
					fullHost := GetHost(fullURL)
					baseHost := GetHost(task.URL)
					if fullHost != "" && baseHost != "" && fullHost == baseHost {
						cc.markVisited(fullURL)
						// Try to send to download queue (chURLs)
						select {
						case cc.chURLs <- fullURL:
							log.Printf("[ExtractWorker-%d] Added new URL to queue: %s", workerID, fullURL)
						case <-cc.done:
							log.Printf("[ExtractWorker-%d] Stopping due to done signal", workerID)
							return
						}
					}
				}
			}
		}
		// Send to index channel
		select {
		case cc.chIndex <- task:
			// Sent
		case <-cc.done:
			log.Printf("[ExtractWorker-%d] Stopping due to done signal", workerID)
			return
		}
	}
	log.Printf("[ExtractWorker-%d] Channel closed, exiting", workerID)
}

// indexWorker ranges over chIndex channel
func (cc *ConcurrentCrawler) indexWorker(workerID int) {
	defer cc.wg.Done()
	log.Printf("[IndexWorker-%d] Started", workerID)
	// Range over index channel
	for task := range cc.chIndex {
		log.Printf("[IndexWorker-%d] Indexing: %s", workerID, task.URL)
		// Add document to index
		cc.index.Add(task.URL, task.Words)
		// Update title if available
		if task.Title != "" {
			if dbIndex, ok := cc.index.(*index.DBIndex); ok {
				if err := dbIndex.UpdateTitle(task.URL, task.Title); err != nil {
					log.Printf("[IndexWorker-%d] Failed to update title for %s: %v", workerID, task.URL, err)
				}
			}
		}
	}
	log.Printf("[IndexWorker-%d] Channel closed, exiting", workerID)
}

// quiescenceDetector detects when the database is quiescent
func (cc *ConcurrentCrawler) quiescenceDetector() {
	defer cc.wg.Done()
	log.Printf("[QuiescenceDetector] Started")
	// Wait for initial crawling to start
	time.Sleep(5 * time.Second)
	// Check done signal every 10 seconds
	for {
		// Check for done signal first
		select {
		case <-cc.done:
			log.Printf("[QuiescenceDetector] Stopping due to done signal")
			return
		default:
			// Get current document count
			initialCount := cc.getDocCount()
			log.Printf("[QuiescenceDetector] Initial doc count: %d", initialCount)
			// Wait 10 seconds
			for i := 0; i < 10; i++ {
				select {
				case <-cc.done:
					log.Printf("[QuiescenceDetector] Stopping due to done signal")
					return
				default:
					time.Sleep(1 * time.Second)
				}
			}
			// Check count again after waiting
			finalCount := cc.getDocCount()
			log.Printf("[QuiescenceDetector] Final doc count: %d (was %d)", finalCount, initialCount)
			// If count hasn't changed, DB is quiescent
			if initialCount == finalCount && initialCount > 0 {
				log.Printf("[QuiescenceDetector] Database is quiescent, stopping crawler")
				cc.stop()
				return
			}
		}
	}
}

// getDocCount gets the current document count from the database
func (cc *ConcurrentCrawler) getDocCount() int {
	if dbIndex, ok := cc.index.(*index.DBIndex); ok {
		return dbIndex.GetDocCount()
	}
	return 0
}

// stop closes the done channel, which signals all workers to stop
func (cc *ConcurrentCrawler) stop() {
	cc.quiescenceMu.Lock()
	defer cc.quiescenceMu.Unlock()
	if cc.stopped {
		return
	}
	cc.stopped = true
	log.Printf("[ConcurrentCrawler] Stopping all goroutines")
	// Close done channel first
	select {
	case <-cc.done:
		// Closed
	default:
		close(cc.done)
	}
	// Close other channels to stop workers
	close(cc.chURLs)
	close(cc.chExtract)
	close(cc.chIndex)
}

// markVisited marks a URL as visited
func (cc *ConcurrentCrawler) markVisited(url string) {
	cc.visitedMu.Lock()
	defer cc.visitedMu.Unlock()
	cc.visited[url] = true
}

// isVisited checks if a URL has been visited
func (cc *ConcurrentCrawler) isVisited(url string) bool {
	cc.visitedMu.Lock()
	defer cc.visitedMu.Unlock()
	return cc.visited[url]
}
