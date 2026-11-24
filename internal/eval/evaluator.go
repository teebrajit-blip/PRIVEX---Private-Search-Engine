package eval

import (
	"math"
	"sort"
)

// JudgedQuery represents a test query with human or oracle-graded relevance (0-3) for documents.
type JudgedQuery struct {
	Query    string         `json:"query"`
	Rankings map[string]int `json:"rankings"` // docID/URL -> relevance score (0: Irrelevant, 1: Relevant, 2: Highly Relevant, 3: Perfect)
}

// MetricsReport aggregates ranking metrics across a judged benchmark query set (Section 8).
type MetricsReport struct {
	TotalQueries int     `json:"total_queries"`
	MeanNDCGAt10 float64 `json:"mean_ndcg_at_10"`
	MeanMRR      float64 `json:"mean_mrr"`
	MeanPAt10    float64 `json:"mean_p_at_10"`
	MAP          float64 `json:"map"` // Mean Average Precision
}

// DCG calculates Discounted Cumulative Gain over graded ratings.
func DCG(ratings []int) float64 {
	var total float64
	for i, rating := range ratings {
		if i == 0 {
			total += float64(rating)
		} else {
			total += float64(rating) / math.Log2(float64(i+2))
		}
	}
	return total
}

// NDCGAt10 calculates normalized DCG@10 using graded relevance judgments.
func NDCGAt10(ranking []string, judgments map[string]int) float64 {
	return NDCGAtK(ranking, judgments, 10)
}

// NDCGAtK calculates normalized DCG at depth K.
func NDCGAtK(ranking []string, judgments map[string]int, k int) float64 {
	if k <= 0 || len(judgments) == 0 {
		return 0
	}

	got := make([]int, k)
	for i, id := range ranking {
		if i >= k {
			break
		}
		got[i] = judgments[id]
	}

	ideal := make([]int, 0, len(judgments))
	for _, rating := range judgments {
		ideal = append(ideal, rating)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(ideal)))
	if len(ideal) > k {
		ideal = ideal[:k]
	}

	denominator := DCG(ideal)
	if denominator == 0 {
		return 0
	}
	return DCG(got) / denominator
}

// PrecisionAtK calculates the proportion of retrieved documents in the top K that are relevant (rating >= threshold).
func PrecisionAtK(ranking []string, judgments map[string]int, k int, threshold int) float64 {
	if k <= 0 || len(ranking) == 0 {
		return 0
	}
	relevantCount := 0
	limit := k
	if len(ranking) < limit {
		limit = len(ranking)
	}
	for i := 0; i < limit; i++ {
		if judgments[ranking[i]] >= threshold {
			relevantCount++
		}
	}
	return float64(relevantCount) / float64(k)
}

// ReciprocalRank finds the reciprocal of the rank of the first relevant document.
func ReciprocalRank(ranking []string, judgments map[string]int, threshold int) float64 {
	for i, id := range ranking {
		if judgments[id] >= threshold {
			return 1.0 / float64(i+1)
		}
	}
	return 0
}

// AveragePrecision computes Average Precision (AP) for a ranked list.
func AveragePrecision(ranking []string, judgments map[string]int, threshold int) float64 {
	relevantTotal := 0
	for _, rating := range judgments {
		if rating >= threshold {
			relevantTotal++
		}
	}
	if relevantTotal == 0 {
		return 0
	}

	hits := 0
	sumPrecisions := 0.0
	for i, id := range ranking {
		if judgments[id] >= threshold {
			hits++
			sumPrecisions += float64(hits) / float64(i+1)
		}
	}
	return sumPrecisions / float64(relevantTotal)
}

// EvaluateAll computes nDCG@10, MRR, P@10, and MAP across all queries.
func EvaluateAll(judgments []JudgedQuery, searchFn func(query string) []string) MetricsReport {
	if len(judgments) == 0 {
		return MetricsReport{}
	}

	threshold := 1 // Relevance score >= 1 is considered relevant
	totalNDCG := 0.0
	totalMRR := 0.0
	totalP10 := 0.0
	totalAP := 0.0

	for _, jq := range judgments {
		rankedDocs := searchFn(jq.Query)
		totalNDCG += NDCGAt10(rankedDocs, jq.Rankings)
		totalMRR += ReciprocalRank(rankedDocs, jq.Rankings, threshold)
		totalP10 += PrecisionAtK(rankedDocs, jq.Rankings, 10, threshold)
		totalAP += AveragePrecision(rankedDocs, jq.Rankings, threshold)
	}

	n := float64(len(judgments))
	return MetricsReport{
		TotalQueries: len(judgments),
		MeanNDCGAt10: totalNDCG / n,
		MeanMRR:      totalMRR / n,
		MeanPAt10:    totalP10 / n,
		MAP:          totalAP / n,
	}
}
