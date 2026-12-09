package main

import (
	"testing"

	"privex/internal/analysis"
	"privex/internal/eval"
	"privex/internal/query"
	"privex/internal/ranking"
)

func TestRankQueryUsesCorpusResults(t *testing.T) {
	analyzer := analysis.DefaultAnalyzer()
	idx := buildIndex([]CorpusDoc{
		{ID: 1, Title: "Privacy search", Body: "Independent search engine"},
		{ID: 2, Title: "BM25 ranking", Body: "Okapi BM25 ranking model"},
	}, analyzer)
	ranker := ranking.NewRanker(ranking.DefaultParams())
	parser := query.NewParser(analyzer)

	got := rankQuery(idx, ranker, parser, "bm25 ranking")
	if len(got) == 0 || got[0] != "2" {
		t.Fatalf("rankQuery() = %v, want document 2 first", got)
	}
}

func TestValidateJudgmentsRejectsUnsupportedSyntax(t *testing.T) {
	parser := query.NewParser(analysis.DefaultAnalyzer())
	judgments := []eval.JudgedQuery{{Query: "privacy OR search"}}

	if err := validateJudgments(judgments, parser); err == nil {
		t.Fatal("validateJudgments() succeeded for unsupported boolean syntax")
	}
}
