package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"privex/internal/analysis"
	"privex/internal/index"
)

func TestSearchQuotedPhrase(t *testing.T) {
	idx := testIndex()

	response := search(t, idx, `"privacy first"`)
	if response.TotalResults != 1 {
		t.Fatalf("total results = %d, want 1", response.TotalResults)
	}
	if len(response.Results) != 1 || response.Results[0].ID != 1 {
		t.Fatalf("results = %#v, want only document 1", response.Results)
	}
}

func TestSearchTermAndQuotedPhrase(t *testing.T) {
	response := search(t, testIndex(), `search "privacy first"`)
	if response.TotalResults != 1 {
		t.Fatalf("total results = %d, want 1", response.TotalResults)
	}
	if len(response.Results) != 1 || response.Results[0].ID != 1 {
		t.Fatalf("results = %#v, want only document 1", response.Results)
	}
}

func TestSearchRejectsBooleanOperators(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, `/api/search?q=`+url.QueryEscape("privacy OR search"), nil)
	req.RemoteAddr = "127.0.0.1:1234"
	rec := httptest.NewRecorder()
	New(testIndex()).Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if !strings.Contains(rec.Body.String(), "boolean operators are not supported") {
		t.Fatalf("body = %q, want unsupported-operator error", rec.Body.String())
	}
}

func testIndex() *index.MemoryIndex {
	analyzer := analysis.DefaultAnalyzer()
	idx := index.NewMemoryIndex()
	for id, body := range []string{
		"privacy first search",
		"privacy focused and first search",
	} {
		tokens := analyzer.Analyze(body)
		positions := make(map[string][]uint32)
		for _, token := range tokens {
			positions[token.Term] = append(positions[token.Term], token.Position)
		}
		idx.AddDocument(index.Document{
			ExternalID:  int64(id + 1),
			URL:         "https://example.test/" + url.PathEscape(body),
			Snippet:     body,
			Lengths:     index.FieldLengths{Body: uint32(len(tokens)), Total: uint32(len(tokens))},
			TotalLength: uint32(len(tokens)),
		}, positions)
	}
	return idx
}

func search(t *testing.T, idx *index.MemoryIndex, query string) searchResponse {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, `/api/search?q=`+url.QueryEscape(query), nil)
	req.RemoteAddr = "127.0.0.1:1234"
	rec := httptest.NewRecorder()
	New(idx).Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	var response searchResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return response
}
