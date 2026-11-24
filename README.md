# PRIVEX — Independent, Privacy-First Search Engine

PRIVEX is an independent search engine written from scratch in Go. It operates on a **two-plane architecture** (offline ingestion and online query serving) connected through immutable on-disk inverted index segments, powered by **Okapi BM25 & BM25F** ranking.

---

## Architecture Overview

```
INGESTION PLANE (Offline / Batch)
Seeds/Sitemaps --> URL FRONTIER --> FETCHER --> EXTRACTOR --> ANALYZER
                   (polite queues)  (robots,    (clean text,   (tokens,
                                     SSRF guard) links)         positions)
                                         |          |                |
                                         v          v                v
                                     PostgreSQL (urls, docs) -> INDEX BUILDER
                                                                     |
                                                                     v
                                                            INDEX SEGMENTS (disk)
                                                                     |
SERVING PLANE (Online / Read-Only / Fast)                            v
User --> HTTPS --> Search API --> Query Parser -----------> Searcher & Ranker
                                  (shared analyzer)         (BM25F + Top-K Heap)
                                                                     |
                                                             Snippet Generator
                                                             (PostgreSQL text)
                                                                     |
                                                            JSON / Embedded UI
```

---

## Architectural Invariants & Corrections

1. **Two Separate Planes**: Search queries never wait on crawlers; query nodes only read immutable segments without locks.
2. **Positional Inverted Index**: All tokens are indexed with their 1-based sequential positions. Stop words are **never removed** at index time to prevent breaking phrases ("to be or not to be") and offset calculations.
3. **BM25 & BM25F Formulation**: Standard Robertson-Spärck Jones IDF:
   $$\text{idf}(t) = \ln\left(1 + \frac{N - n_t + 0.5}{n_t + 0.5}\right)$$
   guaranteed strictly positive for any document frequency, combined with field saturation across title, headings, body, anchor text, and URL tokens.
4. **On-Disk Segments & LSM Compaction**: In-memory posting lists flush to immutable binary segments with $\Delta$-encoded DocIDs and varint compression (`.prvx`), with tombstone tracking and periodic LSM merges.
5. **Privacy as Architecture**:
   - Zero query string recording in access logs or persistent storage.
   - Strict `Referrer-Policy: no-referrer` and `rel="noreferrer noopener"` on all outbound result links.
   - Zero external CDNs, tracking pixels, or third-party cloud AI APIs.
   - Suggestions generated exclusively from indexed document vocabulary and headings (Trie/FST).
6. **Polite, Secure Crawler**:
   - Post-DNS IP validation guarding against SSRF (blocking loopback, RFC1918, link-local, and cloud metadata ranges).
   - Per-host token bucket politeness queues respecting `robots.txt` and `Crawl-delay`.
   - `SELECT ... FOR UPDATE SKIP LOCKED` lease claiming for crash resilience.

---

## Project Structure

```
.
├── cmd/
│   ├── privex-cli/      # Interactive Search CLI
│   ├── privex-server/   # HTTP Serving plane & REST API with embedded UI
│   ├── crawler/         # Polite Ingestion Crawler Worker with SSRF Guard
│   ├── indexer/         # Segment builder & LSM compaction merger
│   └── evaltool/        # Evaluation harness for nDCG@10, MRR, P@10, MAP
├── internal/
│   ├── analysis/        # Unicode tokenizer, normalizer, Porter stemmer
│   ├── api/             # HTTP handlers with query-scrubbed logging
│   ├── config/          # Central configuration
│   ├── eval/            # IR evaluation metrics (nDCG, MRR, P@10, MAP)
│   ├── extractor/       # HTML content density extractor & link collector
│   ├── fetcher/         # SSRF-guarded HTTP client & robots.txt parser
│   ├── frontier/        # Priority & per-host politeness queues
│   ├── index/           # Inverted index buffer, binary segments, postings
│   ├── linkgraph/       # Link topology & anchor text index
│   ├── query/           # Query parser (terms, phrases, boolean operators)
│   ├── ranking/         # Robertson-Spärck Jones BM25/BM25F & Top-K Min-Heap
│   ├── snippet/         # Context window extractor & XSS-safe highlighter
│   ├── store/           # PostgreSQL persistence via pgx
│   └── urlnorm/         # Conservative URL normalizer
├── migrations/          # PostgreSQL schema migrations
├── testdata/            # Sample corpus and judged test queries
├── web/                 # Embedded single-binary static frontend
└── deployments/         # Dockerfile and Docker Compose with PostgreSQL
```

---

## Getting Started

### 1. Prerequisites
- **Go 1.22+**
- **Docker & Docker Compose** (optional, for PostgreSQL)

### 2. Running Unit Tests
```bash
go test -v ./internal/...
```

### 3. Running Components

#### Interactive Search CLI
```bash
go run ./cmd/privex-cli -corpus testdata/corpus.json
# or single query
go run ./cmd/privex-cli -query "privacy architecture"
go run ./cmd/privex-cli -query "\"bm25 ranking\""
```

#### Serving Plane HTTP Server (API + Embedded Web UI)
```bash
go run ./cmd/privex-server -addr :8080 -corpus testdata/corpus.json
# Access http://localhost:8080 in your browser
```

#### Ingestion Plane Polite Crawler Worker
```bash
go run ./cmd/crawler -seed https://golang.org -max-pages 20
```

#### Segment Indexer & LSM Compaction Merger
```bash
go run ./cmd/indexer -corpus testdata/corpus.json -out data/segments -merge
```

#### Benchmark Evaluation Harness (nDCG@10, MRR, P@10, MAP)
```bash
go run ./cmd/evaltool -judgments testdata/judgments.json
```

#### Docker Deployment
```bash
docker compose -f deployments/docker-compose.yml up --build
```
