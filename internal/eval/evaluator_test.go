package eval

import (
	"math"
	"testing"
)

func TestEvaluationMetrics(t *testing.T) {
	// Ideal ranking: doc1 (3), doc2 (2), doc3 (1)
	judgments := map[string]int{
		"doc1": 3,
		"doc2": 2,
		"doc3": 1,
		"doc4": 0,
	}

	perfectRanking := []string{"doc1", "doc2", "doc3", "doc4"}
	ndcgPerfect := NDCGAt10(perfectRanking, judgments)
	if math.Abs(ndcgPerfect-1.0) > 1e-6 {
		t.Errorf("perfect ranking NDCG = %f, want 1.0", ndcgPerfect)
	}

	p10 := PrecisionAtK(perfectRanking, judgments, 10, 1)
	// 3 relevant out of 10 slots = 0.3
	if math.Abs(p10-0.3) > 1e-6 {
		t.Errorf("Precision@10 = %f, want 0.3", p10)
	}

	mrr := ReciprocalRank(perfectRanking, judgments, 1)
	if math.Abs(mrr-1.0) > 1e-6 {
		t.Errorf("MRR = %f, want 1.0", mrr)
	}

	ap := AveragePrecision(perfectRanking, judgments, 1)
	if math.Abs(ap-1.0) > 1e-6 {
		t.Errorf("Average Precision = %f, want 1.0", ap)
	}
}
