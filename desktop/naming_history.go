package main

import (
	"slices"
	"strings"

	"github.com/Xuzeipan/silta/desktop/internal/naming"
)

const maxNamingHistory = 12

// namingRecord stores one completed naming session in memory for the lifetime
// of the current Silta process. Nothing is written to disk.
type namingRecord struct {
	input  string
	kind   string
	format string
	items  []naming.Candidate
}

// namingStore is a bounded MRU in-memory cache of naming sessions keyed by
// (kind, trimmed input). Reopening the window or repeating the same query hits
// this store with zero model calls.
type namingStore struct {
	records []namingRecord
}

func (s *namingStore) Lookup(kind, input string) (namingRecord, bool) {
	input = strings.TrimSpace(input)
	if input == "" {
		return namingRecord{}, false
	}
	for i, rec := range s.records {
		if rec.kind == kind && rec.input == input {
			if i > 0 {
				copy(s.records[1:i+1], s.records[0:i])
				s.records[0] = rec
			}
			return cloneNamingRecord(s.records[0]), true
		}
	}
	return namingRecord{}, false
}

func (s *namingStore) Save(rec namingRecord) {
	rec.input = strings.TrimSpace(rec.input)
	if rec.input == "" || len(rec.items) == 0 {
		return
	}
	rec = cloneNamingRecord(rec)
	for i, existing := range s.records {
		if existing.kind == rec.kind && existing.input == rec.input {
			s.records = slices.Delete(s.records, i, i+1)
			break
		}
	}
	s.records = append([]namingRecord{rec}, s.records...)
	if len(s.records) > maxNamingHistory {
		s.records = s.records[:maxNamingHistory]
	}
}

func (s *namingStore) Recent() []namingRecord {
	if len(s.records) == 0 {
		return nil
	}
	out := make([]namingRecord, len(s.records))
	for i, rec := range s.records {
		out[i] = cloneNamingRecord(rec)
	}
	return out
}

func (s *namingStore) Clear() {
	s.records = nil
}

func cloneNamingRecord(rec namingRecord) namingRecord {
	rec.items = slices.Clone(rec.items)
	return rec
}
