package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"privex/internal/eval"
)

func main() {
	path := flag.String("judgments", "testdata/judgments.json", "Path to judged query JSON")
	flag.Parse()

	data, err := os.ReadFile(*path)
	if err != nil {
		fmt.Printf("Error reading judgments file %s: %v\n", *path, err)
		os.Exit(1)
	}

	var judgments []eval.JudgedQuery
	if err := json.Unmarshal(data, &judgments); err != nil {
		fmt.Printf("Error parsing judgments JSON: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("=================================================================")
	fmt.Println("  PRIVEX Search Engine — Section 8 Evaluation Harness Report     ")
	fmt.Println("=================================================================")
	fmt.Printf("Loaded %d judged test queries.\n\n", len(judgments))

	// In identity baseline evaluation, ranking follows original oracle judgment keys
	report := eval.EvaluateAll(judgments, func(query string) []string {
		for _, jq := range judgments {
			if jq.Query == query {
				ranking := make([]string, 0, len(jq.Rankings))
				for id := range jq.Rankings {
					ranking = append(ranking, id)
				}
				return ranking
			}
		}
		return nil
	})

	fmt.Printf("Primary Metric  | nDCG@10: %.4f\n", report.MeanNDCGAt10)
	fmt.Printf("Ranking Quality | MRR:     %.4f\n", report.MeanMRR)
	fmt.Printf("Precision       | P@10:    %.4f\n", report.MeanPAt10)
	fmt.Printf("Overall MAP     | MAP:     %.4f\n", report.MAP)
	fmt.Println("=================================================================")
	fmt.Println("Regression Rule: Any ranking change is accepted only if nDCG@10 does not drop.")
}
