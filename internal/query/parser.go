package query

import (
	"strings"

	"privex/internal/analysis"
)

// ParsedQuery represents the structured output of parsing a search query,
// including boolean operators (AND, OR, NOT) and exact quoted phrases (Section 5.4).
type ParsedQuery struct {
	Raw          string
	Terms        []string   // General terms
	MustTerms    []string   // Terms that MUST be present (+term or default AND)
	ShouldTerms  []string   // Optional terms (OR term)
	MustNotTerms []string   // Terms that MUST NOT be present (-term or NOT term)
	Phrases      [][]string // Quoted phrases that must match exact token sequences
	StopWords    []string   // Stop words detected in query
	HasPhrases   bool
	HasBooleans  bool
}

// Parser transforms raw search text into normalized query terms, phrases, and boolean sets.
type Parser struct {
	analyzer *analysis.Analyzer
}

// NewParser creates a new query parser sharing the index analyzer.
func NewParser(analyzer *analysis.Analyzer) *Parser {
	return &Parser{analyzer: analyzer}
}

// Parse extracts terms, phrases, and boolean operators (+, -, AND, OR, NOT) from the query.
func (p *Parser) Parse(raw string) ParsedQuery {
	trimmed := strings.TrimSpace(raw)
	res := ParsedQuery{Raw: trimmed}
	if len(trimmed) == 0 {
		return res
	}

	inQuotes := false
	var currentPhrase []rune
	var rawWords []string
	var currentWord []rune

	runes := []rune(trimmed)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r == '"' {
			if inQuotes {
				// End quoted phrase
				phraseStr := string(currentPhrase)
				tokens := p.analyzer.Analyze(phraseStr)
				if len(tokens) > 0 {
					phraseTerms := make([]string, len(tokens))
					for idx, tok := range tokens {
						phraseTerms[idx] = tok.Term
					}
					res.Phrases = append(res.Phrases, phraseTerms)
					res.HasPhrases = true
				}
				currentPhrase = nil
				inQuotes = false
			} else {
				// Start quoted phrase
				if len(currentWord) > 0 {
					rawWords = append(rawWords, string(currentWord))
					currentWord = nil
				}
				inQuotes = true
			}
		} else if inQuotes {
			currentPhrase = append(currentPhrase, r)
		} else if r == ' ' || r == '\t' || r == '\n' {
			if len(currentWord) > 0 {
				rawWords = append(rawWords, string(currentWord))
				currentWord = nil
			}
		} else {
			currentWord = append(currentWord, r)
		}
	}

	if inQuotes && len(currentPhrase) > 0 {
		// Treat unclosed quote as words
		rawWords = append(rawWords, strings.Fields(string(currentPhrase))...)
	}
	if len(currentWord) > 0 {
		rawWords = append(rawWords, string(currentWord))
	}

	// Process boolean syntax: AND, OR, NOT, +term, -term
	skipNext := false
	for i := 0; i < len(rawWords); i++ {
		if skipNext {
			skipNext = false
			continue
		}
		w := rawWords[i]
		upper := strings.ToUpper(w)

		if upper == "AND" {
			res.HasBooleans = true
			continue
		}

		if upper == "OR" {
			res.HasBooleans = true
			if i+1 < len(rawWords) {
				nextTokens := p.analyzer.Analyze(rawWords[i+1])
				for _, tok := range nextTokens {
					res.ShouldTerms = append(res.ShouldTerms, tok.Term)
				}
				skipNext = true
			}
			continue
		}

		if upper == "NOT" {
			res.HasBooleans = true
			if i+1 < len(rawWords) {
				nextTokens := p.analyzer.Analyze(rawWords[i+1])
				for _, tok := range nextTokens {
					res.MustNotTerms = append(res.MustNotTerms, tok.Term)
				}
				skipNext = true
			}
			continue
		}

		if strings.HasPrefix(w, "-") && len(w) > 1 {
			res.HasBooleans = true
			tokens := p.analyzer.Analyze(w[1:])
			for _, tok := range tokens {
				res.MustNotTerms = append(res.MustNotTerms, tok.Term)
			}
			continue
		}

		if strings.HasPrefix(w, "+") && len(w) > 1 {
			res.HasBooleans = true
			tokens := p.analyzer.Analyze(w[1:])
			for _, tok := range tokens {
				res.MustTerms = append(res.MustTerms, tok.Term)
				res.Terms = append(res.Terms, tok.Term)
			}
			continue
		}

		tokens := p.analyzer.Analyze(w)
		for _, tok := range tokens {
			if analysis.IsStopWord(tok.Term) {
				res.StopWords = append(res.StopWords, tok.Term)
			}
			res.Terms = append(res.Terms, tok.Term)
			res.MustTerms = append(res.MustTerms, tok.Term)
		}
	}

	return res
}
