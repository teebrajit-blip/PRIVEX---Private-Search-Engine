package linkgraph

import (
	"sync"
)

// Edge represents a directed link between documents with associated anchor text.
type Edge struct {
	SrcDocID   int64  `json:"src_doc_id"`
	DstURLID   int64  `json:"dst_url_id"`
	DstURL     string `json:"dst_url"`
	AnchorText string `json:"anchor_text"`
}

// Graph manages the web graph topology and anchor text annotations (Section 5.1 & Section 6).
type Graph struct {
	mu           sync.RWMutex
	inboundLinks map[string][]string // targetURL -> list of inbound anchor texts
	edges        []Edge
}

// New creates an empty link graph.
func New() *Graph {
	return &Graph{
		inboundLinks: make(map[string][]string),
	}
}

// AddEdge records a link from srcDocID to dstURL with anchor text.
func (g *Graph) AddEdge(srcDocID, dstURLID int64, dstURL, anchorText string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.edges = append(g.edges, Edge{
		SrcDocID:   srcDocID,
		DstURLID:   dstURLID,
		DstURL:     dstURL,
		AnchorText: anchorText,
	})

	if anchorText != "" {
		g.inboundLinks[dstURL] = append(g.inboundLinks[dstURL], anchorText)
	}
}

// GetAnchorTexts retrieves all inbound anchor text strings pointing to a target URL.
// This is fed into the BM25F anchor field (Section 5.5).
func (g *Graph) GetAnchorTexts(dstURL string) []string {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return append([]string(nil), g.inboundLinks[dstURL]...)
}

// EdgeCount returns total number of edges stored in the graph.
func (g *Graph) EdgeCount() int {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return len(g.edges)
}
