// Package usage records inference requests (model, status, latency, token
// counts) to a JSONL file so operators can see consumption and history.
package usage

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"go.uber.org/zap"
)

// Record is one inference request as seen by the tracking middleware.
type Record struct {
	TS               time.Time `json:"ts"`
	Route            string    `json:"route"` // openai | claude | gemini
	Model            string    `json:"model"`
	Stream           bool      `json:"stream,omitempty"`
	Status           int       `json:"status"`
	LatencyMs        int64     `json:"latency_ms"`
	PromptTokens     int       `json:"prompt_tokens,omitempty"`
	CompletionTokens int       `json:"completion_tokens,omitempty"`
	TotalTokens      int       `json:"total_tokens,omitempty"`
	Error            string    `json:"error,omitempty"`
}

// ModelTotals aggregates token consumption for one model.
type ModelTotals struct {
	Requests         int   `json:"requests"`
	PromptTokens     int64 `json:"prompt_tokens"`
	CompletionTokens int64 `json:"completion_tokens"`
	TotalTokens      int64 `json:"total_tokens"`
	Errors           int   `json:"errors"`
}

// Summary is the aggregate view served by GET /admin/usage/summary.
type Summary struct {
	Today      WindowTotals            `json:"today"`
	Last7Days  WindowTotals            `json:"last_7_days"`
	AllTime    WindowTotals            `json:"all_time"`
	PerModel   map[string]*ModelTotals `json:"per_model"`
	FirstEvent string                  `json:"first_event,omitempty"`
}

// WindowTotals aggregates a time window.
type WindowTotals struct {
	Requests         int   `json:"requests"`
	Errors           int   `json:"errors"`
	PromptTokens     int64 `json:"prompt_tokens"`
	CompletionTokens int64 `json:"completion_tokens"`
	TotalTokens      int64 `json:"total_tokens"`
}

const (
	// compactAtLines triggers compaction; keepLines survive it. The file
	// stays small enough that summary scans are instant.
	compactAtLines = 20000
	keepLines      = 10000
)

// Store appends records to a JSONL file and answers aggregate queries by
// scanning it. Personal-scale traffic keeps the file small; a compaction
// pass caps it.
type Store struct {
	mu    sync.Mutex
	path  string
	lines int // estimate maintained across writes, exact after scans
	log   *zap.Logger
}

// NewStore opens (or creates) the JSONL file at path. The directory is
// created when missing.
func NewStore(path string, log *zap.Logger) *Store {
	return &Store{path: path, log: log}
}

// DefaultPath is where the store lives when deployed: next to the pushed
// session inside the persistent .cookies volume.
func DefaultPath() string {
	return filepath.Join(".cookies", "usage.jsonl")
}

// Add appends one record. Write failures are logged, never fatal: usage
// tracking must not break inference.
func (s *Store) Add(r Record) {
	data, err := json.Marshal(r)
	if err != nil {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		s.log.Warn("usage store: mkdir failed", zap.Error(err))
		return
	}
	f, err := os.OpenFile(s.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		s.log.Warn("usage store: open failed", zap.Error(err))
		return
	}
	if _, err := f.Write(append(data, '\n')); err != nil {
		s.log.Warn("usage store: write failed", zap.Error(err))
	}
	_ = f.Close()

	s.lines++
	if s.lines > compactAtLines {
		s.compactLocked()
	}
}

// compactLocked rewrites the file keeping only the newest keepLines records.
func (s *Store) compactLocked() {
	lines, err := readAllLines(s.path)
	if err != nil || len(lines) <= keepLines {
		return
	}
	kept := lines[len(lines)-keepLines:]
	tmp := s.path + ".tmp"
	data := []byte{}
	for _, ln := range kept {
		data = append(data, ln...)
		data = append(data, '\n')
	}
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		s.log.Warn("usage store: compaction write failed", zap.Error(err))
		return
	}
	if err := os.Rename(tmp, s.path); err != nil {
		s.log.Warn("usage store: compaction rename failed", zap.Error(err))
		_ = os.Remove(tmp)
		return
	}
	s.lines = keepLines
	s.log.Info("usage store compacted", zap.Int("kept", keepLines))
}

// Recent returns the newest records, newest first, capped at limit.
func (s *Store) Recent(limit int) []Record {
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	lines, err := readAllLines(s.path)
	if err != nil {
		return nil
	}
	start := 0
	if len(lines) > limit {
		start = len(lines) - limit
	}
	out := make([]Record, 0, limit)
	for i := len(lines) - 1; i >= start; i-- {
		var r Record
		if json.Unmarshal(lines[i], &r) == nil {
			out = append(out, r)
		}
	}
	return out
}

// Summary aggregates the whole file into time windows and per-model totals.
func (s *Store) Summary() Summary {
	var sum Summary
	sum.PerModel = map[string]*ModelTotals{}

	lines, err := readAllLines(s.path)
	if err != nil {
		return sum
	}
	s.mu.Lock()
	s.lines = len(lines)
	s.mu.Unlock()

	now := time.Now()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	weekStart := dayStart.AddDate(0, 0, -6)

	var firstTS time.Time
	for _, ln := range lines {
		var r Record
		if json.Unmarshal(ln, &r) != nil {
			continue
		}
		if firstTS.IsZero() || r.TS.Before(firstTS) {
			firstTS = r.TS
		}
		addWindow(&sum.AllTime, r)
		if !r.TS.Before(dayStart) {
			addWindow(&sum.Today, r)
		}
		if !r.TS.Before(weekStart) {
			addWindow(&sum.Last7Days, r)
		}
		key := r.Model
		if key == "" {
			key = "(unknown)"
		}
		mt := sum.PerModel[key]
		if mt == nil {
			mt = &ModelTotals{}
			sum.PerModel[key] = mt
		}
		mt.Requests++
		if r.Status >= 400 {
			mt.Errors++
		}
		mt.PromptTokens += int64(r.PromptTokens)
		mt.CompletionTokens += int64(r.CompletionTokens)
		mt.TotalTokens += int64(r.TotalTokens)
	}
	if !firstTS.IsZero() {
		sum.FirstEvent = firstTS.UTC().Format(time.RFC3339)
	}
	return sum
}

func addWindow(w *WindowTotals, r Record) {
	w.Requests++
	if r.Status >= 400 {
		w.Errors++
	}
	w.PromptTokens += int64(r.PromptTokens)
	w.CompletionTokens += int64(r.CompletionTokens)
	w.TotalTokens += int64(r.TotalTokens)
}

func readAllLines(path string) ([][]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var lines [][]byte
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		ln := append([]byte(nil), sc.Bytes()...)
		if len(ln) > 0 {
			lines = append(lines, ln)
		}
	}
	return lines, sc.Err()
}

// sortedModelKeys orders per-model keys for deterministic output.
func sortedModelKeys(m map[string]*ModelTotals) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
