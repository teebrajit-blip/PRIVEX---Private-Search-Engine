package query

import (
	"reflect"
	"testing"

	"privex/internal/analysis"
)

func TestParseTermsAndPhrases(t *testing.T) {
	analyzer := analysis.DefaultAnalyzer()
	parser := NewParser(analyzer)

	q := parser.Parse(`privacy search "open source" "fast retrieval"`)

	if !q.HasPhrases {
		t.Fatalf("expected HasPhrases to be true")
	}

	if len(q.Phrases) != 2 {
		t.Fatalf("expected 2 phrases, got %d", len(q.Phrases))
	}

	expectedPhrase1 := []string{"open", "sourc"}
	expectedPhrase2 := []string{"fast", "retriev"}
	if !reflect.DeepEqual(q.Phrases[0], expectedPhrase1) {
		t.Errorf("phrase 1 mismatch: got %v, want %v", q.Phrases[0], expectedPhrase1)
	}
	if !reflect.DeepEqual(q.Phrases[1], expectedPhrase2) {
		t.Errorf("phrase 2 mismatch: got %v, want %v", q.Phrases[1], expectedPhrase2)
	}
}

func TestParseBooleanOperators(t *testing.T) {
	analyzer := analysis.DefaultAnalyzer()
	parser := NewParser(analyzer)

	q := parser.Parse(`privacy AND indexing NOT tracking -telemetry`)

	if !q.HasBooleans {
		t.Errorf("expected HasBooleans to be true")
	}

	expectedMustNot := []string{"track", "telemetri"}
	if !reflect.DeepEqual(q.MustNotTerms, expectedMustNot) {
		t.Errorf("MustNotTerms mismatch: got %v, want %v", q.MustNotTerms, expectedMustNot)
	}
}
