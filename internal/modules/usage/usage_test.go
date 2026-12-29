package usage

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.uber.org/zap"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	return NewStore(filepath.Join(t.TempDir(), "usage.jsonl"), zap.NewNop())
}

func TestStoreAddAndRecent(t *testing.T) {
	s := testStore(t)
	s.Add(Record{TS: time.Now(), Route: "openai", Model: "gemini-auto", Status: 200, LatencyMs: 900, TotalTokens: 42})
	s.Add(Record{TS: time.Now(), Route: "openai", Model: "gemini-auto", Status: 500, LatencyMs: 100, Error: "boom"})

	recent := s.Recent(10)
	if len(recent) != 2 {
		t.Fatalf("expected 2 records, got %d", len(recent))
	}
	if recent[0].Error != "boom" {
		t.Fatalf("newest first expected, got %+v", recent[0])
	}
}

func TestStoreSummary(t *testing.T) {
	s := testStore(t)
	now := time.Now()
	s.Add(Record{TS: now, Route: "openai", Model: "gemini-auto", Status: 200, PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15})
	s.Add(Record{TS: now, Route: "claude", Model: "gemini-deeper-analysis", Status: 200, PromptTokens: 4, CompletionTokens: 6, TotalTokens: 10})
	s.Add(Record{TS: now.AddDate(0, 0, -10), Route: "openai", Model: "gemini-auto", Status: 200, TotalTokens: 100})

	sum := s.Summary()
	if sum.AllTime.Requests != 3 {
		t.Fatalf("all time requests = %d, want 3", sum.AllTime.Requests)
	}
	if sum.Today.Requests != 2 {
		t.Fatalf("today requests = %d, want 2", sum.Today.Requests)
	}
	if sum.AllTime.TotalTokens != 125 {
		t.Fatalf("all time tokens = %d, want 125", sum.AllTime.TotalTokens)
	}
	if sum.PerModel["gemini-auto"].Requests != 2 {
		t.Fatalf("gemini-auto requests = %d, want 2", sum.PerModel["gemini-auto"].Requests)
	}
	if sum.FirstEvent == "" {
		t.Fatal("first_event should be set")
	}
}

func TestStoreEmptySummary(t *testing.T) {
	s := testStore(t)
	sum := s.Summary()
	if sum.AllTime.Requests != 0 || len(sum.PerModel) != 0 {
		t.Fatalf("empty store should give zero summary, got %+v", sum)
	}
}

func TestFillTokensOpenAIJSON(t *testing.T) {
	rec := &Record{Route: "openai"}
	body := []byte(`{"id":"x","usage":{"prompt_tokens":8,"completion_tokens":1,"total_tokens":9}}`)
	fillTokens(rec, body)
	if rec.TotalTokens != 9 || rec.PromptTokens != 8 {
		t.Fatalf("got %+v", rec)
	}
}

func TestFillTokensOpenAIStream(t *testing.T) {
	rec := &Record{Route: "openai", Stream: true}
	body := []byte("data: {\"choices\":[]}\n\ndata: {\"choices\":[],\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":7,\"total_tokens\":10}}\n\ndata: [DONE]\n")
	fillTokens(rec, body)
	if rec.TotalTokens != 10 || rec.CompletionTokens != 7 {
		t.Fatalf("stream scan got %+v", rec)
	}
}

func TestFillTokensClaude(t *testing.T) {
	rec := &Record{Route: "claude"}
	body := []byte(`{"usage":{"input_tokens":12,"output_tokens":20}}`)
	fillTokens(rec, body)
	if rec.TotalTokens != 32 {
		t.Fatalf("got %+v", rec)
	}
}

func TestFillTokensGeminiNative(t *testing.T) {
	rec := &Record{Route: "gemini"}
	body := []byte(`{"usageMetadata":{"promptTokenCount":5,"candidatesTokenCount":9,"totalTokenCount":14}}`)
	fillTokens(rec, body)
	if rec.TotalTokens != 14 {
		t.Fatalf("got %+v", rec)
	}
}

func TestExtractError(t *testing.T) {
	msg := extractError([]byte(`{"error":{"message":"rate limited badly"}}`))
	if msg != "rate limited badly" {
		t.Fatalf("got %q", msg)
	}
	if extractError([]byte(`not json`)) != "" {
		t.Fatal("non-json should give empty error")
	}
}

func TestCompaction(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "usage.jsonl")
	s := NewStore(path, zap.NewNop())
	s.lines = compactAtLines + 1 // force compaction on next add
	// seed file with enough lines
	f, _ := os.Create(path)
	for i := 0; i < compactAtLines+100; i++ {
		f.WriteString(`{"ts":"2026-01-01T00:00:00Z","status":200}` + "\n")
	}
	f.Close()
	s.Add(Record{TS: time.Now(), Status: 200})
	lines, err := readAllLines(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) > compactAtLines {
		t.Fatalf("compaction did not run, file has %d lines", len(lines))
	}
	if len(lines) != keepLines && len(lines) != keepLines+1 {
		t.Fatalf("unexpected kept lines %d", len(lines))
	}
}
