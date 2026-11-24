package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"privex/internal/analysis"
	"privex/internal/config"
	"privex/internal/index"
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
	corpusPath := flag.String("corpus", "testdata/corpus.json", "Input corpus JSON file")
	segmentDir := flag.String("out", "data/segments", "Target segment directory")
	mergeSegments := flag.Bool("merge", true, "Perform LSM merge after building segment")
	flag.Parse()

	cfg := config.DefaultConfig().Indexer
	if *segmentDir != "" {
		cfg.SegmentDir = *segmentDir
	}

	data, err := os.ReadFile(*corpusPath)
	if err != nil {
		log.Fatalf("failed to read corpus %s: %v", *corpusPath, err)
	}

	var file CorpusFile
	if err := json.Unmarshal(data, &file); err != nil {
		log.Fatalf("failed to parse corpus: %v", err)
	}

	fmt.Println("=================================================================")
	fmt.Println("  PRIVEX Index Builder — Immutable Segment Store & LSM Merger    ")
	fmt.Println("=================================================================")
	fmt.Printf("Building immutable segment from %d documents in %s\n\n",
		len(file.Documents), *corpusPath)

	analyzer := analysis.DefaultAnalyzer()
	idx := index.NewMemoryIndex()

	start := time.Now()
	for _, doc := range file.Documents {
		tokens := analyzer.Analyze(doc.Title + " " + doc.Body)
		positions := make(map[string][]uint32)
		for _, tok := range tokens {
			positions[tok.Term] = append(positions[tok.Term], tok.Position)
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

	segmentPath := filepath.Join(cfg.SegmentDir, fmt.Sprintf("segment_%d.prvx", time.Now().Unix()))
	if err := idx.WriteImmutableSegment(segmentPath); err != nil {
		log.Fatalf("failed to write immutable segment: %v", err)
	}

	duration := time.Since(start)
	fmt.Printf("[Indexer] Immutable segment written successfully:\n")
	fmt.Printf("    Path:       %s\n", segmentPath)
	fmt.Printf("    Documents:  %d\n", idx.TotalDocs())
	fmt.Printf("    Duration:   %v\n\n", duration)

	if *mergeSegments {
		fmt.Println("[Indexer] Running LSM segment compaction / merge check...")
		seg, err := index.LoadImmutableSegment(segmentPath)
		if err != nil {
			log.Fatalf("failed to load segment for merge: %v", err)
		}
		mergedPath := filepath.Join(cfg.SegmentDir, "consolidated_live.prvx")
		if err := index.MergeSegments([]*index.OnDiskSegment{seg}, mergedPath); err != nil {
			log.Fatalf("failed to consolidate segment: %v", err)
		}
		fmt.Printf("    Consolidated live segment generated at %s\n", mergedPath)
	}

	fmt.Println("\nIndex build completed successfully.")
}
