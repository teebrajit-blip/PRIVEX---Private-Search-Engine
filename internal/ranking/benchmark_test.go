package ranking

import (
	"fmt"
	"sort"
	"testing"
	"time"

	"privex/internal/analysis"
	"privex/internal/index"
	"privex/internal/query"
)

func buildBenchmarkIndex(numDocs int) (*index.MemoryIndex, *analysis.Analyzer) {
	analyzer := analysis.DefaultAnalyzer()
	idx := index.NewMemoryIndex()

	topics := []struct {
		title string
		body  string
	}{
		{
			title: "Inverted Index and Positional Postings in Go",
			body:  "PRIVEX implements an inverted index with positional postings, delta encoding, and varint compression for fast search.",
		},
		{
			title: "Okapi BM25 and BM25F Field Ranking",
			body:  "BM25 ranking uses non-linear term saturation and document length normalization across title, headings, and body fields.",
		},
		{
			title: "Privacy Architecture and Zero Query Logging",
			body:  "User query strings are scrubbed from HTTP access logs and outbound links include rel noopener noreferrer to prevent leaks.",
		},
		{
			title: "Polite Web Crawler Frontier and SSRF Guards",
			body:  "The crawler frontier enforces per-host politeness queues, honors robots.txt, and blocks private IP ranges against SSRF.",
		},
		{
			title: "Top-K Min-Heap Selection and Immutable Segments",
			body:  "Lock-free immutable segments and a bounded top-k min-heap keep query tail latency predictable under concurrent reads.",
		},
	}

	for i := 0; i < numDocs; i++ {
		t := topics[i%len(topics)]
		title := fmt.Sprintf("%s #%d", t.title, i+1)
		body := fmt.Sprintf("%s Document %d benchmarks token analysis, posting traversal, and BM25 scoring.", t.body, i+1)

		tokens := analyzer.Analyze(title + " " + body)
		positions := make(map[string][]uint32)
		for _, tok := range tokens {
			positions[tok.Term] = append(positions[tok.Term], tok.Position)
		}

		titleTokens := analyzer.Analyze(title)
		bodyTokens := analyzer.Analyze(body)
		idx.AddDocument(index.Document{
			ExternalID: int64(i + 1),
			URL:        fmt.Sprintf("https://privex.local/bench/%d", i+1),
			Title:      title,
			Snippet:    body,
			Lengths: index.FieldLengths{
				Title: uint32(len(titleTokens)),
				Body:  uint32(len(bodyTokens)),
				Total: uint32(len(tokens)),
			},
			TotalLength: uint32(len(tokens)),
		}, positions)
	}

	return idx, analyzer
}

func reportLatencyPercentiles(b *testing.B, durations []time.Duration) {
	b.Helper()
	if len(durations) == 0 {
		return
	}
	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	p50 := durations[len(durations)*50/100]
	p95Idx := len(durations) * 95 / 100
	if p95Idx >= len(durations) {
		p95Idx = len(durations) - 1
	}
	p95 := durations[p95Idx]
	b.ReportMetric(float64(p50.Microseconds()), "p50_us")
	b.ReportMetric(float64(p95.Microseconds()), "p95_us")
}

func BenchmarkIndexBuild10k(b *testing.B) {
	for b.Loop() {
		idx, _ := buildBenchmarkIndex(10000)
		if idx.TotalDocs() != 10000 {
			b.Fatalf("expected 10000 docs, got %d", idx.TotalDocs())
		}
	}
}

func BenchmarkBM25Search10k(b *testing.B) {
	idx, analyzer := buildBenchmarkIndex(10000)
	ranker := NewRanker(DefaultParams())
	parser := query.NewParser(analyzer)
	parsed := parser.Parse("bm25 ranking saturation")

	durations := make([]time.Duration, 0, b.N)
	b.ResetTimer()
	for b.Loop() {
		start := time.Now()
		results := ranker.Search(idx, parsed.Terms, 10)
		durations = append(durations, time.Since(start))
		if len(results) == 0 {
			b.Fatal("expected non-empty search results")
		}
	}
	b.StopTimer()
	reportLatencyPercentiles(b, durations)
}

func BenchmarkPhraseSearch10k(b *testing.B) {
	idx, analyzer := buildBenchmarkIndex(10000)
	ranker := NewRanker(DefaultParams())
	parser := query.NewParser(analyzer)
	parsed := parser.Parse(`"inverted index"`)

	durations := make([]time.Duration, 0, b.N)
	b.ResetTimer()
	for b.Loop() {
		start := time.Now()
		docIDs := idx.MatchPhrase(parsed.Phrases[0])
		results := ranker.ScoreCandidates(idx, docIDs, parsed.Phrases[0], 10)
		durations = append(durations, time.Since(start))
		if len(results) == 0 {
			b.Fatal("expected non-empty phrase search results")
		}
	}
	b.StopTimer()
	reportLatencyPercentiles(b, durations)
}
