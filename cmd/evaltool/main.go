package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strconv"

	"privex/internal/analysis"
	"privex/internal/eval"
	"privex/internal/index"
	"privex/internal/query"
	"privex/internal/ranking"
)

type CorpusDoc struct {
	ID    int64  `json:"id"`
	URL   string `json:"url"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

type CorpusFile struct {
	Documents []CorpusDoc `json:"documents"`
}

func main() {
	judgmentsPath := flag.String("judgments", "testdata/judgments.json", "Path to judged query JSON")
	corpusPath := flag.String("corpus", "testdata/corpus.json", "Path to corpus JSON")
	flag.Parse()

	judgmentsData, err := os.ReadFile(*judgmentsPath)
	if err != nil {
		fmt.Printf("Error reading judgments file %s: %v\n", *judgmentsPath, err)
		os.Exit(1)
	}

	var judgments []eval.JudgedQuery
	if err := json.Unmarshal(judgmentsData, &judgments); err != nil {
		fmt.Printf("Error parsing judgments JSON: %v\n", err)
		os.Exit(1)
	}

	corpusData, err := os.ReadFile(*corpusPath)
	if err != nil {
		fmt.Printf("Error reading corpus file %s: %v\n", *corpusPath, err)
		os.Exit(1)
	}
	var corpus CorpusFile
	if err := json.Unmarshal(corpusData, &corpus); err != nil {
		fmt.Printf("Error parsing corpus JSON: %v\n", err)
		os.Exit(1)
	}

	analyzer := analysis.DefaultAnalyzer()
	idx := buildIndex(corpus.Documents, analyzer)
	ranker := ranking.NewRanker(ranking.DefaultParams())
	parser := query.NewParser(analyzer)
	if err := validateJudgments(judgments, parser); err != nil {
		fmt.Printf("Invalid judgments: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("=================================================================")
	fmt.Println("  PRIVEX Search Engine — Search Quality Evaluation Report        ")
	fmt.Println("=================================================================")
	fmt.Printf("Indexed %d documents; evaluating %d judged queries.\n\n",
		idx.TotalDocs(), len(judgments))

	report := eval.EvaluateAll(judgments, func(rawQuery string) []string {
		return rankQuery(idx, ranker, parser, rawQuery)
	})

	fmt.Printf("Primary Metric  | nDCG@10: %.4f\n", report.MeanNDCGAt10)
	fmt.Printf("Ranking Quality | MRR:     %.4f\n", report.MeanMRR)
	fmt.Printf("Precision       | P@10:    %.4f\n", report.MeanPAt10)
	fmt.Printf("Overall MAP     | MAP:     %.4f\n", report.MAP)
	fmt.Println("=================================================================")
}

func buildIndex(documents []CorpusDoc, analyzer *analysis.Analyzer) *index.MemoryIndex {
	idx := index.NewMemoryIndex()
	for _, doc := range documents {
		tokens := analyzer.Analyze(doc.Title + " " + doc.Body)
		positions := make(map[string][]uint32)
		for _, token := range tokens {
			positions[token.Term] = append(positions[token.Term], token.Position)
		}

		titleTokens := analyzer.Analyze(doc.Title)
		bodyTokens := analyzer.Analyze(doc.Body)
		idx.AddDocument(index.Document{
			ExternalID: doc.ID,
			URL:        doc.URL,
			Title:      doc.Title,
			Snippet:    doc.Body,
			Lengths: index.FieldLengths{
				Title: uint32(len(titleTokens)),
				Body:  uint32(len(bodyTokens)),
				Total: uint32(len(tokens)),
			},
			TotalLength: uint32(len(tokens)),
		}, positions)
	}
	return idx
}

func rankQuery(idx *index.MemoryIndex, ranker *ranking.Ranker, parser *query.Parser, rawQuery string) []string {
	parsed := parser.Parse(rawQuery)
	scored := ranker.Search(idx, parsed.Terms, 10)

	rankedIDs := make([]string, len(scored))
	for i, result := range scored {
		rankedIDs[i] = strconv.FormatInt(result.ExternalID, 10)
	}
	return rankedIDs
}

func validateJudgments(judgments []eval.JudgedQuery, parser *query.Parser) error {
	for _, judgment := range judgments {
		parsed := parser.Parse(judgment.Query)
		if parsed.HasBooleans || parsed.HasPhrases || len(parsed.Terms) == 0 {
			return fmt.Errorf("%q must contain plain search terms only", judgment.Query)
		}
	}
	return nil
}
