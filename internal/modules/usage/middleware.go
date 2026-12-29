package usage

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"go.uber.org/zap"
)

// trackedPrefixes are the inference API surfaces. Admin and docs routes are
// never tracked.
var trackedPrefixes = []string{"/openai/", "/claude/", "/gemini/"}

// IsTracked reports whether the request is an inference call worth recording.
func IsTracked(c fiber.Ctx) bool {
	if c.Method() != fiber.MethodPost {
		return false
	}
	path := c.Path()
	if strings.HasSuffix(path, "/count_tokens") {
		return false
	}
	for _, p := range trackedPrefixes {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

func routeOf(path string) string {
	switch {
	case strings.HasPrefix(path, "/openai/"):
		return "openai"
	case strings.HasPrefix(path, "/claude/"):
		return "claude"
	case strings.HasPrefix(path, "/gemini/"):
		return "gemini"
	}
	return ""
}

// requestHints extracts the model and stream flag from the request body.
// Missing fields are fine — the record is still useful without them.
type requestHints struct {
	Model  string `json:"model"`
	Stream bool   `json:"stream"`
}

// openaiUsage is the OpenAI-compatible usage block.
type openaiUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// Middleware returns a fiber handler that records inference requests into the
// store. Token counts are parsed from the response body when it is buffered
// (non-streaming responses, plus any stream content fiber has buffered).
func Middleware(store *Store, log *zap.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		if !IsTracked(c) {
			return c.Next()
		}

		start := time.Now()
		var hints requestHints
		_ = json.Unmarshal(c.Body(), &hints)

		err := c.Next()

		rec := Record{
			TS:        start,
			Route:     routeOf(c.Path()),
			Model:     hints.Model,
			Stream:    hints.Stream,
			Status:    c.Response().StatusCode(),
			LatencyMs: time.Since(start).Milliseconds(),
		}

		body := c.Response().Body()
		fillTokens(&rec, body)
		if rec.Status >= 400 {
			rec.Error = extractError(body)
		}

		store.Add(rec)
		return err
	}
}

// fillTokens best-effort parses token usage out of a response body in any of
// the three protocol shapes. Streaming bodies are scanned for the last usage
// chunk; partial or absent usage simply leaves the counters at zero.
func fillTokens(rec *Record, body []byte) {
	if len(body) == 0 {
		return
	}
	switch rec.Route {
	case "openai":
		if u, ok := scanLastUsageOpenAI(body); ok {
			rec.PromptTokens = u.PromptTokens
			rec.CompletionTokens = u.CompletionTokens
			rec.TotalTokens = u.TotalTokens
		}
	case "claude":
		var probe struct {
			Usage struct {
				InputTokens  int `json:"input_tokens"`
				OutputTokens int `json:"output_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal(body, &probe) == nil {
			rec.PromptTokens = probe.Usage.InputTokens
			rec.CompletionTokens = probe.Usage.OutputTokens
			rec.TotalTokens = probe.Usage.InputTokens + probe.Usage.OutputTokens
		}
	case "gemini":
		var probe struct {
			UsageMetadata struct {
				PromptTokenCount     int `json:"promptTokenCount"`
				CandidatesTokenCount int `json:"candidatesTokenCount"`
				TotalTokenCount      int `json:"totalTokenCount"`
			} `json:"usageMetadata"`
		}
		if json.Unmarshal(body, &probe) == nil {
			rec.PromptTokens = probe.UsageMetadata.PromptTokenCount
			rec.CompletionTokens = probe.UsageMetadata.CandidatesTokenCount
			rec.TotalTokens = probe.UsageMetadata.TotalTokenCount
		}
	}
}

// scanLastUsageOpenAI handles both plain JSON responses and SSE streams: it
// looks for the last occurrence of a "usage" object in the body.
func scanLastUsageOpenAI(body []byte) (openaiUsage, bool) {
	var u openaiUsage

	// Non-streaming: the whole body is one JSON document.
	var doc struct {
		Usage openaiUsage `json:"usage"`
	}
	if json.Unmarshal(body, &doc) == nil && doc.Usage.TotalTokens > 0 {
		return doc.Usage, true
	}

	// Streaming: scan data lines backwards for a usage object.
	lines := strings.Split(string(body), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		ln := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(ln, "data:") || !strings.Contains(ln, `"usage"`) {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(ln, "data:"))
		if payload == "[DONE]" {
			continue
		}
		var chunk struct {
			Usage *openaiUsage `json:"usage"`
		}
		if json.Unmarshal([]byte(payload), &chunk) == nil && chunk.Usage != nil {
			return *chunk.Usage, true
		}
	}
	return u, false
}

// extractError pulls a short, secret-free error message out of an error body.
func extractError(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	var probe struct {
		Error any `json:"error"`
	}
	if json.Unmarshal(body, &probe) != nil || probe.Error == nil {
		return ""
	}
	switch v := probe.Error.(type) {
	case string:
		return truncate(v, 200)
	case map[string]any:
		if msg, ok := v["message"].(string); ok {
			return truncate(msg, 200)
		}
	}
	return ""
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
