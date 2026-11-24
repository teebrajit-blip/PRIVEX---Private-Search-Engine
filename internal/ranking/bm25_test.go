package ranking

import (
	"math"
	"testing"

	"privex/internal/index"
)

func TestIDFAlwaysPositive(t *testing.T) {
	// Section 2 Correction #9: idf = ln(1 + (N - n + 0.5)/(n + 0.5)) must always be > 0
	tests := []struct {
		N  uint32
		df uint32
	}{
		{N: 100, df: 100}, // Term in every single document
		{N: 100, df: 1},   // Rare term
		{N: 1, df: 1},     // Single document corpus
		{N: 1000000, df: 1000000},
	}

	for _, tt := range tests {
		idf := ComputeIDF(tt.N, tt.df)
		if idf <= 0 {
			t.Errorf("ComputeIDF(%d, %d) = %f, expected > 0", tt.N, tt.df, idf)
		}
	}
}

func TestBM25HandComputedExample(t *testing.T) {
	N := uint32(2)
	df := uint32(1)
	tf := 2.0
	docLen := 5.0
	avgdl := 4.5
	k1 := 1.2
	b := 0.75

	idf := ComputeIDF(N, df)
	expectedIDF := math.Log(2.0)
	if math.Abs(idf-expectedIDF) > 1e-6 {
		t.Fatalf("idf mismatch: got %f, want %f", idf, expectedIDF)
	}

	score := ScoreTerm(tf, docLen, avgdl, idf, k1, b)
	expectedScore := math.Log(2.0) * (4.0 / 3.0)
	if math.Abs(score-expectedScore) > 1e-6 {
		t.Fatalf("score mismatch: got %f, want %f", score, expectedScore)
	}
}

func TestBM25FTitleWeightOverBody(t *testing.T) {
	idx := index.NewMemoryIndex()

	// Doc 1: term "golang" is in Title
	idx.AddDocument(index.Document{
		ExternalID: 1,
		URL:        "https://example.com/doc1",
		Title:      "golang",
		Lengths: index.FieldLengths{
			Title: 1,
			Body:  10,
			Total: 11,
		},
		TotalLength: 11,
	}, map[string][]uint32{
		"golang": {1}, // pos 1 = title
	})

	// Doc 2: term "golang" is in Body
	idx.AddDocument(index.Document{
		ExternalID: 2,
		URL:        "https://example.com/doc2",
		Title:      "documentation",
		Lengths: index.FieldLengths{
			Title: 1,
			Body:  10,
			Total: 11,
		},
		TotalLength: 11,
	}, map[string][]uint32{
		"golang": {5}, // pos 5 = body
	})

	ranker := NewRanker(DefaultParams())
	results := ranker.Search(idx, []string{"golang"}, 2)

	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}

	// Doc 1 (match in title) must outrank Doc 2 (match in body) due to BM25F title weight
	if results[0].ExternalID != 1 {
		t.Errorf("expected Doc 1 (title match) to rank first, got Doc %d", results[0].ExternalID)
	}
	if results[0].Score <= results[1].Score {
		t.Errorf("expected title score (%f) > body score (%f)", results[0].Score, results[1].Score)
	}
}

func TestDomainCap(t *testing.T) {
	idx := index.NewMemoryIndex()

	// Add 3 documents from the same domain
	for i := 1; i <= 3; i++ {
		idx.AddDocument(index.Document{
			ExternalID:  int64(i),
			URL:         "https://spammydomain.com/page",
			TotalLength: 5,
		}, map[string][]uint32{
			"privacy": {1},
		})
	}

	// Add 1 document from another domain
	idx.AddDocument(index.Document{
		ExternalID:  4,
		URL:         "https://otherdomain.org/page",
		TotalLength: 5,
	}, map[string][]uint32{
		"privacy": {1},
	})

	params := DefaultParams()
	params.MaxPerDomain = 2 // Cap 2 per domain
	ranker := NewRanker(params)

	results := ranker.Search(idx, []string{"privacy"}, 10)

	spammydomainCount := 0
	for _, res := range results {
		if res.Domain == "spammydomain.com" {
			spammydomainCount++
		}
	}

	if spammydomainCount > 2 {
		t.Errorf("expected at most 2 results from spammydomain.com, got %d", spammydomainCount)
	}
}
