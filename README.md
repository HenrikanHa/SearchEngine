# USF Search Engine

A full-featured web search engine built in Go, implementing TF-IDF ranking, concurrent web crawling, and efficient indexing with both in-memory and SQLite backends.

## Features

- **Web Crawling**: Concurrent and sequential crawler implementations with robots.txt compliance
- **Text Processing**: HTML extraction, stemming, stopword filtering
- **Indexing**: Dual indexing backends (in-memory and SQLite) for flexible deployment
- **Search Algorithm**: TF-IDF (Term Frequency-Inverse Document Frequency) ranking
- **Web Interface**: Clean, responsive search UI with real-time results
- **REST API**: JSON API endpoint for programmatic access

## Architecture

### Core Components

- **Crawler**: Concurrent web crawler with rate limiting and robots.txt support
- **Indexer**: Flexible indexing system supporting both memory and persistent storage
- **Search Engine**: TF-IDF-based ranking algorithm for relevant results
- **Web Server**: HTTP server with search interface and API endpoints

### Key Technologies

- **Go**: High-performance concurrent programming
- **SQLite**: Persistent index storage
- **Snowball Stemmer**: Word stemming for better search matching
- **HTML Parsing**: Content extraction from web pages

## Installation

1. Clone the repository:
```bash
git clone <your-repo-url>
cd SearchEngine
```

2. Install dependencies:
```bash
go mod download
```

3. Build the project:
```bash
go build -o search-engine ./cmd/server
```

## Usage

### Basic Usage

Start the search engine with default settings:
```bash
./search-engine
```

The server will start on `http://localhost:8080`

### Command Line Options

```bash
./search-engine [options]

Options:
  -index string      Index type: inmem or sqlite (default "sqlite")
  
  -dbpath string     Path to SQLite database file (default "searchindex.db")
  
  -crawler string    Crawler type: concurrent or sequential (default "concurrent")

  -concurrent int    Number of goroutines for concurrent crawler (default 5)
  
  -queuesize int     Task queue size for concurrent crawler (default 1000)
  
  -addr string       HTTP listen address (default ":8080")
  
  -seed string       Seed URL to start crawling from (default "https://example.com")
```

### Examples

Run with in-memory index:
```bash
./search-engine -index inmem
```

Run with custom database path:
```bash
./search-engine -dbpath ./data/index.db
```

Run with more concurrent workers:
```bash
./search-engine -concurrent 10 -queuesize 2000
```

## API

### Search Endpoint

**GET** `/api/search?query=<search term>`

Returns JSON array of search results:
```json
[
  {
    "Doc": "path/to/document.html",
    "Title": "Document Title",
    "Score": 0.1234
  }
]
```

### Web Interface

Visit `http://localhost:8080` for the interactive search interface.

## Testing

Run the test suite:
```bash
go test ./...
```

Or run tests for a specific package:
```bash
go test ./internal/index/... -v
```

The tests use sample documents from the `testdata/` directory to verify TF-IDF functionality. Test files are located alongside the code they test (e.g., `internal/index/tfidf_test.go`).

## Project Structure

```
.
├── cmd/
│   └── server/
│       └── main.go                    # Web server and main entry point
├── internal/
│   ├── crawler/                       # Web crawler implementations
│   │   ├── crawl.go                   # Crawler utilities
│   │   ├── concurrent.go              # Concurrent crawler
│   │   └── sequential_crawler.go      # Sequential crawler
│   ├── extract/                       # HTML content extraction
│   │   └── extract.go
│   ├── http/                          # HTTP utilities
│   │   └── write.go                   # JSON response utilities
│   ├── index/                         # Index implementations
│   │   ├── index_types.go             # Index interface and types
│   │   ├── db_index.go                # SQLite index implementation
│   │   ├── mem_index.go               # In-memory index implementation
│   │   └── tfidf_test.go              # Index tests
│   └── search/                        # Search utilities
│       ├── stem.go                    # Word stemming
│       ├── stopwords.go               # Stopword filtering
│       ├── robots.go                  # Robots.txt parser
│       └── normalize.go               # Word normalization
├── static/                            # Web assets
│   └── style.css                      # Stylesheet
├── testdata/                          # Sample documents for testing
└── stopwords-en.txt                   # Stopword list
```

## Performance

- **Concurrent Crawling**: Configurable worker pool for parallel page fetching
- **Efficient Indexing**: SQLite backend for persistent, scalable storage
- **Fast Search**: Optimized TF-IDF calculations with caching
- **Rate Limiting**: Respects robots.txt crawl-delay directives

## License

Copyright (c) 2024 Thanh Cong Nguyen. All Rights Reserved.

This software is proprietary and confidential. Unauthorized copying, modification, distribution, or use is strictly prohibited without express written permission.

## Skills Demonstrated

- **Concurrent Programming**: Goroutines, channels, worker pools
- **Database Design**: SQLite schema design and optimization
- **Web Scraping**: HTML parsing, robots.txt compliance
- **Information Retrieval**: TF-IDF algorithm implementation
- **System Design**: Modular architecture with interfaces
- **API Development**: RESTful endpoints and JSON responses
- **Full-Stack Development**: Backend Go server with frontend UI
