package index

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestVarintDeltaPostings(t *testing.T) {
	original := []Posting{
		{DocID: 10, Positions: []uint32{1, 5, 8}},
		{DocID: 25, Positions: []uint32{2, 3}},
		{DocID: 30, Positions: []uint32{100}},
	}

	encoded := EncodeVarintPostings(original)
	decoded, err := DecodeVarintPostings(encoded)
	if err != nil {
		t.Fatalf("DecodeVarintPostings failed: %v", err)
	}

	if !reflect.DeepEqual(original, decoded) {
		t.Errorf("varint delta encoding mismatch:\ngot:  %+v\nwant: %+v", decoded, original)
	}
}

func TestImmutableSegmentRoundtripAndMerge(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "privex_segment_test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	idx1 := NewMemoryIndex()
	idx1.AddDocument(Document{
		ExternalID:  1,
		URL:         "https://example.com/doc1",
		Title:       "Doc One",
		Snippet:     "Content for doc one",
		TotalLength: 10,
	}, map[string][]uint32{
		"privex": {1},
		"search": {2, 5},
	})

	idx1.AddDocument(Document{
		ExternalID:  2,
		URL:         "https://example.com/doc2",
		Title:       "Doc Two",
		Snippet:     "Content for doc two",
		TotalLength: 15,
	}, map[string][]uint32{
		"search": {1},
		"engine": {2},
	})

	seg1Path := filepath.Join(tmpDir, "segment_001.prvx")
	if err := idx1.WriteImmutableSegment(seg1Path); err != nil {
		t.Fatalf("WriteImmutableSegment error: %v", err)
	}

	seg1, err := LoadImmutableSegment(seg1Path)
	if err != nil {
		t.Fatalf("LoadImmutableSegment error: %v", err)
	}

	if seg1.DocCount != 2 {
		t.Fatalf("expected doc count 2, got %d", seg1.DocCount)
	}

	// Read postings for "search"
	postings, err := seg1.ReadPostings("search")
	if err != nil {
		t.Fatalf("ReadPostings error: %v", err)
	}
	if len(postings) != 2 {
		t.Fatalf("expected 2 postings for 'search', got %d", len(postings))
	}

	// Tombstone doc 1
	seg1.Tombstone(1)
	postingsAfterTombstone, err := seg1.ReadPostings("search")
	if err != nil {
		t.Fatalf("ReadPostings error after tombstone: %v", err)
	}
	if len(postingsAfterTombstone) != 1 || postingsAfterTombstone[0].DocID != 2 {
		t.Errorf("tombstone filter failed: %v", postingsAfterTombstone)
	}

	// Merge segment (compaction)
	mergedPath := filepath.Join(tmpDir, "merged.prvx")
	if err := MergeSegments([]*OnDiskSegment{seg1}, mergedPath); err != nil {
		t.Fatalf("MergeSegments failed: %v", err)
	}

	mergedSeg, err := LoadImmutableSegment(mergedPath)
	if err != nil {
		t.Fatalf("LoadImmutableSegment merged error: %v", err)
	}
	// Tombstoned doc1 should be completely purged
	if mergedSeg.DocCount != 1 {
		t.Errorf("expected merged doc count 1, got %d", mergedSeg.DocCount)
	}
}
