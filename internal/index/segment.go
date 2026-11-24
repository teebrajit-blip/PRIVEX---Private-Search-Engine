package index

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// Magic bytes identifying PRIVEX segment files
const SegmentMagic uint32 = 0x50525658 // "PRVX"
const SegmentVersion uint32 = 2

// TermEntry represents a term index entry in the on-disk dictionary.
type TermEntry struct {
	Term           string
	DocFrequency   uint32
	PostingsOffset uint64
	PostingsLength uint64
}

// OnDiskSegment represents an immutable segment stored on disk.
type OnDiskSegment struct {
	Path       string
	DocCount   uint32
	Terms      []TermEntry
	TermIndex  map[string]int // term -> index in Terms slice for binary search / O(1)
	Docs       map[uint32]Document
	Tombstones map[uint32]struct{}
	mu         sync.RWMutex
}

// Tombstone marks a document as deleted/superseded in this segment.
func (s *OnDiskSegment) Tombstone(docID uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Tombstones == nil {
		s.Tombstones = make(map[uint32]struct{})
	}
	s.Tombstones[docID] = struct{}{}
}

// IsTombstoned checks if a document is deleted.
func (s *OnDiskSegment) IsTombstoned(docID uint32) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, exists := s.Tombstones[docID]
	return exists
}

// EncodeVarintPostings encodes postings using delta-encoding for DocIDs and positions,
// compressed via variable byte encoding (varint).
func EncodeVarintPostings(postings []Posting) []byte {
	buf := make([]byte, 0, len(postings)*16)
	var varintBuf [10]byte

	// Write number of postings
	n := binary.PutUvarint(varintBuf[:], uint64(len(postings)))
	buf = append(buf, varintBuf[:n]...)

	var prevDocID uint32 = 0
	for _, p := range postings {
		// Delta-encode DocID
		deltaDocID := p.DocID - prevDocID
		prevDocID = p.DocID
		n = binary.PutUvarint(varintBuf[:], uint64(deltaDocID))
		buf = append(buf, varintBuf[:n]...)

		// Write term frequency (number of positions)
		n = binary.PutUvarint(varintBuf[:], uint64(len(p.Positions)))
		buf = append(buf, varintBuf[:n]...)

		// Delta-encode positions
		var prevPos uint32 = 0
		for _, pos := range p.Positions {
			deltaPos := pos - prevPos
			prevPos = pos
			n = binary.PutUvarint(varintBuf[:], uint64(deltaPos))
			buf = append(buf, varintBuf[:n]...)
		}
	}
	return buf
}

// DecodeVarintPostings decodes delta-encoded varint bytes back into Postings.
func DecodeVarintPostings(data []byte) ([]Posting, error) {
	reader := bytes.NewReader(data)

	numPostings, err := binary.ReadUvarint(reader)
	if err != nil {
		return nil, err
	}

	postings := make([]Posting, numPostings)
	var prevDocID uint32 = 0

	for i := uint64(0); i < numPostings; i++ {
		deltaDocID, err := binary.ReadUvarint(reader)
		if err != nil {
			return nil, fmt.Errorf("read docID delta: %w", err)
		}
		docID := prevDocID + uint32(deltaDocID)
		prevDocID = docID

		tf, err := binary.ReadUvarint(reader)
		if err != nil {
			return nil, fmt.Errorf("read tf: %w", err)
		}

		positions := make([]uint32, tf)
		var prevPos uint32 = 0
		for j := uint64(0); j < tf; j++ {
			deltaPos, err := binary.ReadUvarint(reader)
			if err != nil {
				return nil, fmt.Errorf("read pos delta: %w", err)
			}
			pos := prevPos + uint32(deltaPos)
			prevPos = pos
			positions[j] = pos
		}

		postings[i] = Posting{
			DocID:     docID,
			Positions: positions,
		}
	}

	return postings, nil
}

// WriteImmutableSegment flushes an in-memory index write buffer to an immutable on-disk segment.
func (idx *MemoryIndex) WriteImmutableSegment(path string) error {
	idx.mu.RLock()
	defer idx.mu.RUnlock()

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	tmpPath := path + ".tmp"
	f, err := os.Create(tmpPath)
	if err != nil {
		return err
	}
	defer f.Close()

	// 1. Header: Magic (4B) + Version (4B) + DocCount (4B) + TermCount (4B)
	terms := make([]string, 0, len(idx.postings))
	for t := range idx.postings {
		terms = append(terms, t)
	}
	sort.Strings(terms)

	var header [16]byte
	binary.BigEndian.PutUint32(header[0:4], SegmentMagic)
	binary.BigEndian.PutUint32(header[4:8], SegmentVersion)
	binary.BigEndian.PutUint32(header[8:12], uint32(len(idx.docs)))
	binary.BigEndian.PutUint32(header[12:16], uint32(len(terms)))
	if _, err := f.Write(header[:]); err != nil {
		return err
	}

	// 2. Document Table: Internal DocID, ExternalID, Field Lengths, URL, Title, Snippet
	for _, doc := range idx.docs {
		var docHeader [36]byte
		binary.BigEndian.PutUint32(docHeader[0:4], doc.DocID)
		binary.BigEndian.PutUint64(docHeader[4:12], uint64(doc.ExternalID))
		binary.BigEndian.PutUint32(docHeader[12:16], doc.Lengths.Title)
		binary.BigEndian.PutUint32(docHeader[16:20], doc.Lengths.Headings)
		binary.BigEndian.PutUint32(docHeader[20:24], doc.Lengths.Body)
		binary.BigEndian.PutUint32(docHeader[24:28], doc.Lengths.URL)
		binary.BigEndian.PutUint32(docHeader[28:32], doc.Lengths.Anchor)
		binary.BigEndian.PutUint32(docHeader[32:36], doc.TotalLength)
		if _, err := f.Write(docHeader[:]); err != nil {
			return err
		}
		// String fields length-prefixed
		if err := writeLengthPrefixedString(f, doc.URL); err != nil {
			return err
		}
		if err := writeLengthPrefixedString(f, doc.Title); err != nil {
			return err
		}
		if err := writeLengthPrefixedString(f, doc.Snippet); err != nil {
			return err
		}
	}

	// 3. Postings Data Block
	// Keep track of offsets for the dictionary
	termOffsets := make(map[string][2]uint64, len(terms))
	postingsStartOffset, err := f.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}

	currentOffset := uint64(postingsStartOffset)
	for _, term := range terms {
		encoded := EncodeVarintPostings(idx.postings[term])
		offset := currentOffset
		length := uint64(len(encoded))
		if _, err := f.Write(encoded); err != nil {
			return err
		}
		termOffsets[term] = [2]uint64{offset, length}
		currentOffset += length
	}

	// 4. Term Dictionary Block at end: (Term, DF, PostingsOffset, PostingsLength)
	dictOffset, err := f.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}

	for _, term := range terms {
		if err := writeLengthPrefixedString(f, term); err != nil {
			return err
		}
		var dictEntry [20]byte
		binary.BigEndian.PutUint32(dictEntry[0:4], idx.docFreq[term])
		binary.BigEndian.PutUint64(dictEntry[4:12], termOffsets[term][0])
		binary.BigEndian.PutUint64(dictEntry[12:20], termOffsets[term][1])
		if _, err := f.Write(dictEntry[:]); err != nil {
			return err
		}
	}

	// 5. Footer: Dictionary Offset (8B) + Final Magic (4B)
	var footer [12]byte
	binary.BigEndian.PutUint64(footer[0:8], uint64(dictOffset))
	binary.BigEndian.PutUint32(footer[8:12], SegmentMagic)
	if _, err := f.Write(footer[:]); err != nil {
		return err
	}

	if err := f.Close(); err != nil {
		return err
	}

	return os.Rename(tmpPath, path)
}

// LoadImmutableSegment loads an on-disk immutable segment metadata and dictionary for zero-lock querying.
func LoadImmutableSegment(path string) (*OnDiskSegment, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	// Verify Header
	var header [16]byte
	if _, err := io.ReadFull(f, header[:]); err != nil {
		return nil, err
	}
	magic := binary.BigEndian.Uint32(header[0:4])
	version := binary.BigEndian.Uint32(header[4:8])
	docCount := binary.BigEndian.Uint32(header[8:12])
	termCount := binary.BigEndian.Uint32(header[12:16])

	if magic != SegmentMagic || version != SegmentVersion {
		return nil, errors.New("invalid or incompatible PRIVEX segment format")
	}

	// Read Document Table
	docs := make(map[uint32]Document, docCount)
	for i := uint32(0); i < docCount; i++ {
		var docHeader [36]byte
		if _, err := io.ReadFull(f, docHeader[:]); err != nil {
			return nil, err
		}
		docID := binary.BigEndian.Uint32(docHeader[0:4])
		extID := int64(binary.BigEndian.Uint64(docHeader[4:12]))
		url, err := readLengthPrefixedString(f)
		if err != nil {
			return nil, err
		}
		title, err := readLengthPrefixedString(f)
		if err != nil {
			return nil, err
		}
		snippet, err := readLengthPrefixedString(f)
		if err != nil {
			return nil, err
		}

		doc := Document{
			DocID:      docID,
			ExternalID: extID,
			URL:        url,
			Title:      title,
			Snippet:    snippet,
			Lengths: FieldLengths{
				Title:    binary.BigEndian.Uint32(docHeader[12:16]),
				Headings: binary.BigEndian.Uint32(docHeader[16:20]),
				Body:     binary.BigEndian.Uint32(docHeader[20:24]),
				URL:      binary.BigEndian.Uint32(docHeader[24:28]),
				Anchor:   binary.BigEndian.Uint32(docHeader[28:32]),
				Total:    binary.BigEndian.Uint32(docHeader[32:36]),
			},
			TotalLength: binary.BigEndian.Uint32(docHeader[32:36]),
		}
		docs[docID] = doc
	}

	// Read Footer to find dictionary offset
	if _, err := f.Seek(-12, io.SeekEnd); err != nil {
		return nil, err
	}
	var footer [12]byte
	if _, err := io.ReadFull(f, footer[:]); err != nil {
		return nil, err
	}
	dictOffset := binary.BigEndian.Uint64(footer[0:8])
	footerMagic := binary.BigEndian.Uint32(footer[8:12])
	if footerMagic != SegmentMagic {
		return nil, errors.New("corrupt segment footer")
	}

	// Read Term Dictionary
	if _, err := f.Seek(int64(dictOffset), io.SeekStart); err != nil {
		return nil, err
	}

	terms := make([]TermEntry, termCount)
	termIndex := make(map[string]int, termCount)
	for i := uint32(0); i < termCount; i++ {
		term, err := readLengthPrefixedString(f)
		if err != nil {
			return nil, err
		}
		var entryData [20]byte
		if _, err := io.ReadFull(f, entryData[:]); err != nil {
			return nil, err
		}
		df := binary.BigEndian.Uint32(entryData[0:4])
		offset := binary.BigEndian.Uint64(entryData[4:12])
		length := binary.BigEndian.Uint64(entryData[12:20])

		entry := TermEntry{
			Term:           term,
			DocFrequency:   df,
			PostingsOffset: offset,
			PostingsLength: length,
		}
		terms[i] = entry
		termIndex[term] = int(i)
	}

	return &OnDiskSegment{
		Path:       path,
		DocCount:   docCount,
		Terms:      terms,
		TermIndex:  termIndex,
		Docs:       docs,
		Tombstones: make(map[uint32]struct{}),
	}, nil
}

// ReadPostings loads the postings list for a given term from the on-disk segment.
func (s *OnDiskSegment) ReadPostings(term string) ([]Posting, error) {
	idx, found := s.TermIndex[term]
	if !found {
		return nil, nil
	}
	entry := s.Terms[idx]

	f, err := os.Open(s.Path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	if _, err := f.Seek(int64(entry.PostingsOffset), io.SeekStart); err != nil {
		return nil, err
	}

	data := make([]byte, entry.PostingsLength)
	if _, err := io.ReadFull(f, data); err != nil {
		return nil, err
	}

	rawPostings, err := DecodeVarintPostings(data)
	if err != nil {
		return nil, err
	}

	// Filter out tombstoned documents
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.Tombstones) == 0 {
		return rawPostings, nil
	}

	active := make([]Posting, 0, len(rawPostings))
	for _, p := range rawPostings {
		if _, deleted := s.Tombstones[p.DocID]; !deleted {
			active = append(active, p)
		}
	}
	return active, nil
}

// MergeSegments consolidates multiple immutable segments into one clean segment (LSM compaction),
// purging any tombstoned documents and re-encoding with continuous DocIDs (Section 5.4).
func MergeSegments(segments []*OnDiskSegment, destPath string) error {
	newIdx := NewMemoryIndex()

	for _, seg := range segments {
		for docID, doc := range seg.Docs {
			if seg.IsTombstoned(docID) {
				continue
			}
			// Collect postings for this document
			termPositions := make(map[string][]uint32)
			for _, termEntry := range seg.Terms {
				postings, err := seg.ReadPostings(termEntry.Term)
				if err != nil {
					continue
				}
				for _, p := range postings {
					if p.DocID == docID {
						termPositions[termEntry.Term] = p.Positions
						break
					}
				}
			}
			newIdx.AddDocument(doc, termPositions)
		}
	}

	return newIdx.WriteImmutableSegment(destPath)
}

func writeLengthPrefixedString(w io.Writer, s string) error {
	b := []byte(s)
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(b)))
	if _, err := w.Write(lenBuf[:]); err != nil {
		return err
	}
	_, err := w.Write(b)
	return err
}

func readLengthPrefixedString(r io.Reader) (string, error) {
	var lenBuf [4]byte
	if _, err := io.ReadFull(r, lenBuf[:]); err != nil {
		return "", err
	}
	length := binary.BigEndian.Uint32(lenBuf[:])
	b := make([]byte, length)
	if _, err := io.ReadFull(r, b); err != nil {
		return "", err
	}
	return string(b), nil
}
