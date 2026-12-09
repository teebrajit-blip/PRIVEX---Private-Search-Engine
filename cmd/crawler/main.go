package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"privex/internal/config"
	"privex/internal/extractor"
	"privex/internal/fetcher"
	"privex/internal/frontier"
	"privex/internal/linkgraph"
	"privex/internal/urlnorm"
)

func main() {
	seedURL := flag.String("seed", "https://golang.org", "Initial seed URL to crawl")
	maxPages := flag.Int("max-pages", 10, "Maximum pages to crawl in this batch")
	flag.Parse()

	cfg := config.DefaultConfig().Crawler
	f := frontier.New()
	fetchClient := fetcher.New(cfg.MaxBodyBytes)
	graph := linkgraph.New()

	normSeed, err := urlnorm.Normalize(*seedURL)
	if err != nil {
		log.Fatalf("invalid seed URL %q: %v", *seedURL, err)
	}

	u, _ := url.Parse(normSeed)
	f.Add(normSeed, u.Hostname(), 10, 0)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	fmt.Println("=================================================================")
	fmt.Println("  PRIVEX Ingestion Plane — Polite & SSRF-Guarded Crawler Worker ")
	fmt.Println("=================================================================")
	fmt.Printf("Starting focused crawl from seed: %s (Max pages: %d)\n\n", normSeed, *maxPages)

	pagesCrawled := 0
	for pagesCrawled < *maxPages {
		select {
		case <-ctx.Done():
			fmt.Println("\nShutdown signal received. Stopping crawler gracefully...")
			return
		default:
		}

		item, ok := f.Claim()
		if !ok {
			time.Sleep(200 * time.Millisecond)
			continue
		}

		fmt.Printf("[Crawler] Fetching: %s (Depth: %d)...\n", item.URL, item.Depth)
		resp, body, err := fetchClient.Fetch(ctx, item.URL)
		if err != nil {
			fmt.Printf("    -> Failed: %v\n", err)
			continue
		}
		if resp == nil || len(body) == 0 {
			continue
		}

		doc, err := extractor.Extract(item.URL, bytes.NewReader(body))
		if err != nil {
			fmt.Printf("    -> Extraction failed: %v\n", err)
			continue
		}

		pagesCrawled++
		fmt.Printf("    -> Extracted title: %q (%d body words, %d links)\n",
			doc.Title, len(doc.Body), len(doc.Links))

		// Process extracted links
		if item.Depth < cfg.MaxDepth {
			for _, link := range doc.Links {
				normLink, err := urlnorm.Normalize(link.URL)
				if err != nil {
					continue
				}
				linkU, err := url.Parse(normLink)
				if err != nil {
					continue
				}

				// Record in link graph
				graph.AddEdge(int64(pagesCrawled), 0, normLink, link.AnchorText)

				// Frontier politeness: add new link with decreased priority
				if f.Add(normLink, linkU.Hostname(), item.Priority-1, item.Depth+1) {
					// Polite per-host spacing
					f.Requeue(item, cfg.DefaultDelay)
				}
			}
		}

		// Enforce politeness delay between fetches
		time.Sleep(cfg.DefaultDelay)
	}

	fmt.Printf("\nCrawl complete. Successfully extracted %d pages. Recorded %d link edges.\n",
		pagesCrawled, graph.EdgeCount())
}
