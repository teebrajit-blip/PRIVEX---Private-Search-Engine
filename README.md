# PRIVEX — Privacy-First Search MVP

PRIVEX is a Go search prototype for searching a local JSON corpus. The CLI and HTTP server each build an in-memory positional index at startup and use BM25-style ranking. The server includes an embedded search page, JSON API, and evaluation tooling.

## What Works Today

```
testdata/corpus.json
        |
   Analyzer
        |
 In-memory index ---> CLI search
        |
 Search API ---> Embedded web UI
        |
 BM25-style ranking, snippets, suggestions
```

- The CLI and HTTP server load `testdata/corpus.json` into memory.
- The HTTP API serves search, suggestions, document metadata, statistics, and health endpoints.
- Quoted phrase searches, including mixed term-plus-phrase queries, use positional matching.
- Search results use BM25F-style scoring and generated snippets.
- The evaluator runs actual corpus rankings for the included plain-term judgments and reports nDCG@10, MRR, P@10, and MAP.
- The Docker Compose deployment runs the corpus-backed HTTP server.

## Current Limitations

- The server is corpus-backed and in-memory; its index is rebuilt on every restart.
- The crawler fetches and extracts pages but does not persist or index them.
- The indexer writes segments from a corpus, but the server does not load those segments.
- PostgreSQL schema and connection code are groundwork only and are not used by the MVP server.
- Crawler, indexer, PostgreSQL, and server are not yet connected as a persistent ingestion-to-serving pipeline.
- Boolean query operators are not supported by the CLI or HTTP API; the CLI prints a message and HTTP returns 400.

The two-plane crawler, PostgreSQL-backed persistence, and immutable-segment serving design remain future integration goals, not claims about the current deployment.

---

## Project Structure

```
.
├── cmd/
│   ├── privex-cli/      # Interactive Search CLI
│   ├── privex-server/   # Corpus-backed HTTP API and embedded UI
│   ├── crawler/         # Standalone crawler and HTML extraction demo
│   ├── indexer/         # Corpus-to-segment builder and merger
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
│   ├── query/           # Query parser for terms, phrases, and boolean-token detection
│   ├── ranking/         # Robertson-Spärck Jones BM25/BM25F & Top-K Min-Heap
│   ├── snippet/         # Context window extractor & XSS-safe highlighter
│   ├── store/           # PostgreSQL connection wrapper (not used by MVP)
│   └── urlnorm/         # Conservative URL normalizer
├── migrations/          # PostgreSQL schema migrations
├── testdata/            # Sample corpus and judged test queries
├── web/                 # Embedded single-binary static frontend
└── deployments/         # Dockerfile and Docker Compose with PostgreSQL
```

---

## Getting Started

### 1. Prerequisites
- **Go 1.24+**
- **Docker & Docker Compose** (optional, for PostgreSQL)

### 2. Running Tests
```bash
go test ./...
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
The crawler currently fetches and extracts pages in a standalone run; it does not save them to the search corpus or index.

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
This starts the corpus-backed HTTP server. PostgreSQL is not required by the current MVP deployment.

---

## Privacy & Threat Model

- **Zero Query Logging:** HTTP handlers scrub query parameters so user search queries are never written to server logs.
- **Ephemeral Rate-Limit Hashing:** Client IPs used for rate limiting are hashed in memory with a rotating salt rather than stored in plaintext.
- **No Referer Leaks or Trackers:** Outbound result links use `rel="noopener noreferrer"`, and the embedded UI (`web/`) ships with zero third-party analytics, cookies, or external API calls.

## Architectural Tradeoffs

- **Single-Node In-Memory Go vs. Distributed Stack (Kafka / Kubernetes / Microservices):** For corpora up to tens of thousands of documents, a single Go binary with a `sync.RWMutex`-guarded inverted index and Top-K min-heap serves queries in milliseconds without network hops or operational overhead.
- **JSON Corpus vs. PostgreSQL:** Reading `testdata/corpus.json` into memory keeps setup zero-dependency (`go run ./cmd/privex-server`). `internal/store/postgres.go` and `migrations/` are included as schema groundwork rather than a required runtime dependency.
- **Shared Analyzer & Positional Postings:** Indexing and querying share `analysis.DefaultAnalyzer()` (Unicode tokenizer + Porter stemmer) so terms normalize identically across build and query time, while positional postings support exact `"quoted phrase"` matching.

## Evaluation & Benchmarks

### Search Quality (`cmd/evaltool`)
Evaluated on `testdata/corpus.json` (250 documents) and `testdata/judgments.json` (35 judged queries):
```bash
go run ./cmd/evaltool -judgments testdata/judgments.json -corpus testdata/corpus.json
```
- **nDCG@10:** `0.6638`
- **MRR:** `0.9571`
- **P@10:** `0.1629`
- **MAP:** `0.4920`

### 10,000-Document Performance (`internal/ranking/benchmark_test.go`)
Measured on Windows (`amd64`, 13th Gen Intel Core i7-13620H) via:
```bash
go test "-run=^$" "-bench=." -benchmem ./internal/ranking
```
- **Index Build (10k docs):** `3.43 s` (`254.6 MB/op`)
- **BM25 Search (10k docs):** `9.30 ms/op` (`p50: 8.20 ms`, `p95: 14.23 ms`)
- **Phrase Search (10k docs):** `4.88 ms/op` (`p50: 4.53 ms`, `p95: 8.10 ms`)
