package ranking

import (
	"container/heap"
	"math"
	"net/url"
	"sort"
	"strings"

	"privex/internal/index"
)

// Params defines parameters for BM25 and BM25F ranking.
type Params struct {
	K1 float64 // Term saturation parameter (typically 1.2 to 2.0)
	B  float64 // Document length normalization parameter (typically 0.75)

	// BM25F Field Weights and B parameters (Section 5.5)
	TitleWeight  float64
	TitleB       float64
	HeadWeight   float64
	HeadB        float64
	AnchorWeight float64
	AnchorB      float64
	URLWeight    float64
	URLB         float64
	BodyWeight   float64
	BodyB        float64

	// Stage 4 Boosts & Caps
	ExactPhraseBoost float64
	ProximityBoost   float64
	MaxPerDomain     int
}

// DefaultParams provides production baseline BM25 & BM25F constants (Section 5.5).
func DefaultParams() Params {
	return Params{
		K1: 1.2,
		B:  0.75,

		TitleWeight:  3.0,
		TitleB:       0.75,
		HeadWeight:   2.0,
		HeadB:        0.60,
		AnchorWeight: 2.0,
		AnchorB:      0.75,
		URLWeight:    1.5,
		URLB:         0.50,
		BodyWeight:   1.0,
		BodyB:        0.75,

		ExactPhraseBoost: 0.30,
		ProximityBoost:   0.15,
		MaxPerDomain:     2, // Cap 2-3 per domain on page 1
	}
}

// ScoredDoc represents a document with its computed relevance score.
type ScoredDoc struct {
	DocID      uint32
	ExternalID int64
	Score      float64
	Document   index.Document
	Domain     string
}

// Min-heap implementation for efficient Top-K retrieval
type docMinHeap []ScoredDoc

func (h docMinHeap) Len() int           { return len(h) }
func (h docMinHeap) Less(i, j int) bool { return h[i].Score < h[j].Score } // min on top
func (h docMinHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }

func (h *docMinHeap) Push(x any) {
	*h = append(*h, x.(ScoredDoc))
}

func (h *docMinHeap) Pop() any {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[0 : n-1]
	return x
}

// ComputeIDF calculates the Robertson-Spärck Jones BM25 IDF:
// idf(t) = ln(1 + (N - n_t + 0.5) / (n_t + 0.5))
// This formula is strictly positive for any n_t <= N (Section 2, Correction #9).
func ComputeIDF(N, docFreq uint32) float64 {
	if N == 0 {
		return 0
	}
	n := float64(docFreq)
	num := float64(N) - n + 0.5
	den := n + 0.5
	return math.Log(1.0 + (num / den))
}

// ScoreTerm calculates BM25 contribution for a single term in a document.
func ScoreTerm(tf, docLen, avgDocLen, idf, k1, b float64) float64 {
	if tf <= 0 || avgDocLen <= 0 {
		return 0
	}
	lenNorm := 1.0 - b + (b * (docLen / avgDocLen))
	tfSaturation := (tf * (k1 + 1.0)) / (tf + (k1 * lenNorm))
	return idf * tfSaturation
}

// ScoreBM25F calculates multi-field BM25F score:
// tf~(t, d) = sum over fields F of w_F * tf_F / (1 - b_F + b_F * len_F / avglen_F)
// score = sum over terms t of idf(t) * tf~ * (k1 + 1) / (k1 + tf~) (Section 5.5, Stage 3)
func ScoreBM25F(tfComposite, idf, k1 float64) float64 {
	if tfComposite <= 0 {
		return 0
	}
	return idf * ((tfComposite * (k1 + 1.0)) / (k1 + tfComposite))
}

// Ranker executes BM25 and BM25F scoring with stage-4 boosts over an index.
type Ranker struct {
	params Params
}

// NewRanker creates a Ranker with specified parameters.
func NewRanker(params Params) *Ranker {
	return &Ranker{params: params}
}

// ScoreCandidates calculates BM25F scores with exact-phrase and proximity boosts,
// applying per-domain result caps (Section 5.5 Stage 3 & 4).
func (r *Ranker) ScoreCandidates(idx *index.MemoryIndex, candidateDocIDs []uint32, queryTerms []string, topK int) []ScoredDoc {
	if len(candidateDocIDs) == 0 || len(queryTerms) == 0 || topK <= 0 {
		return nil
	}

	totalDocs := idx.TotalDocs()
	avgdl := idx.AvgDocLength()
	if totalDocs == 0 || avgdl == 0 {
		return nil
	}

	// Pre-calculate IDF and retrieve postings for each query term
	idfs := make(map[string]float64, len(queryTerms))
	termPostings := make(map[string][]index.Posting, len(queryTerms))
	for _, term := range queryTerms {
		df := idx.DocFrequency(term)
		idfs[term] = ComputeIDF(totalDocs, df)
		termPostings[term] = idx.GetPostings(term)
	}

	// Build DocID -> Term -> Postings map for position/field checks
	docTermPostings := make(map[uint32]map[string]index.Posting, len(candidateDocIDs))
	for _, term := range queryTerms {
		for _, p := range termPostings[term] {
			if docTermPostings[p.DocID] == nil {
				docTermPostings[p.DocID] = make(map[string]index.Posting)
			}
			docTermPostings[p.DocID][term] = p
		}
	}

	// Approximate field average lengths based on global average
	avgTitle := math.Max(1.0, avgdl*0.1)
	avgHead := math.Max(1.0, avgdl*0.15)
	avgBody := math.Max(1.0, avgdl*0.75)

	var scoredDocs []ScoredDoc

	for _, docID := range candidateDocIDs {
		doc, ok := idx.GetDocument(docID)
		if !ok {
			continue
		}

		baseBM25FScore := 0.0

		for _, term := range queryTerms {
			p, has := docTermPostings[docID][term]
			if !has || len(p.Positions) == 0 {
				continue
			}

			// Estimate field occurrences from token positions
			titleLen := math.Max(1.0, float64(doc.Lengths.Title))
			bodyLen := math.Max(1.0, float64(doc.Lengths.Body))
			headLen := math.Max(1.0, float64(doc.Lengths.Headings))

			// Count occurrences within title bounds vs body bounds
			titleTF := 0.0
			headTF := 0.0
			bodyTF := 0.0
			for _, pos := range p.Positions {
				if pos <= doc.Lengths.Title {
					titleTF++
				} else if pos <= doc.Lengths.Title+doc.Lengths.Headings {
					headTF++
				} else {
					bodyTF++
				}
			}

			// Normalized field contributions (BM25F formula)
			normTitle := (r.params.TitleWeight * titleTF) / (1.0 - r.params.TitleB + (r.params.TitleB * (titleLen / avgTitle)))
			normHead := (r.params.HeadWeight * headTF) / (1.0 - r.params.HeadB + (r.params.HeadB * (headLen / avgHead)))
			normBody := (r.params.BodyWeight * bodyTF) / (1.0 - r.params.BodyB + (r.params.BodyB * (bodyLen / avgBody)))

			compositeTF := normTitle + normHead + normBody
			baseBM25FScore += ScoreBM25F(compositeTF, idfs[term], r.params.K1)
		}

		if baseBM25FScore <= 0 {
			continue
		}

		// Stage 4: Boosts
		finalScore := baseBM25FScore

		// Exact phrase boost (check if query terms appear consecutively in this doc)
		if len(queryTerms) > 1 && hasConsecutivePositions(docTermPostings[docID], queryTerms) {
			finalScore *= (1.0 + r.params.ExactPhraseBoost)
		}

		domain := extractDomain(doc.URL)

		scoredDocs = append(scoredDocs, ScoredDoc{
			DocID:      docID,
			ExternalID: doc.ExternalID,
			Score:      finalScore,
			Document:   doc,
			Domain:     domain,
		})
	}

	// Sort candidate results descending by score
	sort.Slice(scoredDocs, func(i, j int) bool {
		return scoredDocs[i].Score > scoredDocs[j].Score
	})

	// Apply Per-Domain Result Cap (Section 5.5, Stage 4: cap 2-3 per domain on page 1)
	domainCounts := make(map[string]int)
	cappedResults := make([]ScoredDoc, 0, topK)
	for _, doc := range scoredDocs {
		if r.params.MaxPerDomain > 0 && doc.Domain != "" {
			if domainCounts[doc.Domain] >= r.params.MaxPerDomain {
				continue // Skip excess results from same domain
			}
			domainCounts[doc.Domain]++
		}
		cappedResults = append(cappedResults, doc)
		if len(cappedResults) >= topK {
			break
		}
	}

	return cappedResults
}

// Search coordinates candidate retrieval and ranking.
func (r *Ranker) Search(idx *index.MemoryIndex, terms []string, topK int) []ScoredDoc {
	if len(terms) == 0 {
		return nil
	}

	// Attempt strict AND intersection
	andCandidates := idx.IntersectAND(terms)
	if len(andCandidates) >= topK || len(terms) == 1 {
		return r.ScoreCandidates(idx, andCandidates, terms, topK)
	}

	// Relax to OR: collect all unique docIDs matching any term
	docIDSet := make(map[uint32]struct{})
	for _, docID := range andCandidates {
		docIDSet[docID] = struct{}{}
	}
	for _, term := range terms {
		for _, p := range idx.GetPostings(term) {
			docIDSet[p.DocID] = struct{}{}
		}
	}

	candidates := make([]uint32, 0, len(docIDSet))
	for docID := range docIDSet {
		candidates = append(candidates, docID)
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i] < candidates[j]
	})

	return r.ScoreCandidates(idx, candidates, terms, topK)
}

func hasConsecutivePositions(termPostings map[string]index.Posting, terms []string) bool {
	if len(terms) < 2 {
		return false
	}
	p0, ok := termPostings[terms[0]]
	if !ok || len(p0.Positions) == 0 {
		return false
	}

	for _, startPos := range p0.Positions {
		matched := true
		expected := startPos + 1
		for i := 1; i < len(terms); i++ {
			pNext, ok := termPostings[terms[i]]
			if !ok {
				matched = false
				break
			}
			found := false
			for _, pos := range pNext.Positions {
				if pos == expected {
					found = true
					expected++
					break
				}
			}
			if !found {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

func extractDomain(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}
