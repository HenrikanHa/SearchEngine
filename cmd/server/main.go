package main

import (
	"context"
	"flag"
	"html/template"
	"log"
	nethttp "net/http"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"search-engine/internal/crawler"
	httputil "search-engine/internal/http"
	"search-engine/internal/index"
)

var pageTmpl = template.Must(template.New("page").Parse(`<!DOCTYPE html>
<html>
<head>
  <meta charset="utf-8">
  <title>USF Search Engine</title>
  <meta name="viewport" content="width=device-width,initial-scale=1">
  <link rel="stylesheet" href="/static/style.css">
</head>
<body>
  <h1>USF Search Engine</h1>

  <form action="/search" method="GET">
    <input type="text" name="query" value="{{.Query}}" placeholder="Enter your search query..." autofocus>
    <button type="submit">Search</button>
  </form>

  {{if .Results}}
  <ol class="results">
    {{range .Results}}
      <li>
        <a href="{{.Doc}}" target="_blank" rel="noopener">
          {{if .Title}}{{.Title}}{{else}}{{.Doc}}{{end}}
        </a>
        <small class="score">{{printf "%.4f" .Score}}</small>
      </li>
    {{end}}
  </ol>
  {{else if .Query}}
    <p><em>No relevant results found.</em></p>
  {{end}}
</body>
</html>`))

func main() {
	indexType := flag.String("index", "sqlite", "Index type: inmem or sqlite")
	dbPath := flag.String("dbpath", "searchindex.db", "Path to the SQLite database file")
	crawlerType := flag.String("crawler", "concurrent", "Crawler type: concurrent or sequential")
	concurrency := flag.Int("concurrent", 5, "Number of goroutines (for concurrent crawler)")
	queueSize := flag.Int("queuesize", 1000, "Task queue size (for concurrent crawler)")
	addr := flag.String("addr", ":8080", "HTTP listen address")
	seed := flag.String("seed", "https://www.usfca.edu", "Seed URL to crawl")
	flag.Parse()

	const stopwordsFile = "stopwords-en.txt"

	var idx index.Index
	if strings.ToLower(*indexType) == "sqlite" {
		dbi, err := index.NewDBIndex(stopwordsFile, *dbPath)
		if err != nil {
			log.Fatalf("[Main] failed to init DB index: %v", err)
		}
		idx = dbi
	} else {
		idx = index.NewMemIndex(stopwordsFile)
	}

	var cc *crawler.ConcurrentCrawler
	var sc *crawler.SequentialCrawler
	if strings.ToLower(*crawlerType) == "sequential" {
		sc = crawler.NewSequentialCrawler(idx, *concurrency)
		log.Println("Using sequential crawler")
		go sc.Begin(*seed)
	} else {
		cc = crawler.NewConcurrentCrawler(idx, *concurrency, *queueSize)
		log.Println("Using concurrent crawler")
		go cc.Run(*seed)
	}

	nethttp.Handle("/static/", nethttp.StripPrefix("/static/", nethttp.FileServer(nethttp.Dir("static"))))

	// Home page
	nethttp.HandleFunc("/", func(w nethttp.ResponseWriter, r *nethttp.Request) {
		_ = pageTmpl.Execute(w, map[string]any{
			"Query":   "",
			"Results": nil,
		})
	})

	// Search page (ranked: TfIdf)
	nethttp.HandleFunc("/search", func(w nethttp.ResponseWriter, r *nethttp.Request) {
		q := r.URL.Query().Get("query")

		// Compute results with cancellation/timeout
		resCh := make(chan []index.ScoredDoc, 1)
		go func() { resCh <- idx.TfIdf(q) }()

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		var results []index.ScoredDoc
		select {
		case <-ctx.Done():
			nethttp.Error(w, "search cancelled or timed out", nethttp.StatusRequestTimeout)
			return
		case results = <-resCh:
		}

		if err := pageTmpl.Execute(w, map[string]any{
			"Query":   q,
			"Results": results,
		}); err != nil {
			nethttp.Error(w, "template error", nethttp.StatusInternalServerError)
		}
	})

	nethttp.HandleFunc("/api/search", func(w nethttp.ResponseWriter, r *nethttp.Request) {
		q := r.URL.Query().Get("query")
		httputil.WriteJSON(w, idx.TfIdf(q))
	})

	url := "http://localhost" + *addr
	log.Printf("Server running at %s", url)

	// Open browser automatically after a short delay
	go func() {
		time.Sleep(1 * time.Second) // Wait for server to start
		openBrowser(url)
	}()

	log.Fatal(nethttp.ListenAndServe(*addr, nil))
}

// openBrowser opens the default browser to the specified URL
func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", url)
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	default:
		log.Printf("Unable to open browser on %s. Please open %s manually", runtime.GOOS, url)
		return
	}

	if err := cmd.Start(); err != nil {
		log.Printf("Failed to open browser: %v. Please open %s manually", err, url)
	}
}
