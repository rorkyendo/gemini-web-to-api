package server

import (
	"net/http/httptest"
	"testing"

	"gemini-web-to-api/internal/commons/configs"

	"github.com/gofiber/fiber/v3"
	"go.uber.org/zap"
)

func newAuthedApp(t *testing.T, apiKey string) *fiber.App {
	t.Helper()
	cfg := &configs.Config{}
	cfg.Server.APIKey = apiKey
	app := fiber.New()
	if auth := NewAPIKeyAuth(cfg, zap.NewNop()); auth != nil {
		app.Use(auth)
	}
	app.Get("/health", func(c fiber.Ctx) error { return c.SendStatus(200) })
	app.Get("/admin/cookies", func(c fiber.Ctx) error { return c.SendStatus(200) })
	app.Post("/admin/cookies", func(c fiber.Ctx) error { return c.SendStatus(200) })
	app.Post("/openai/v1/chat/completions", func(c fiber.Ctx) error { return c.SendStatus(200) })
	return app
}

func doReq(t *testing.T, app *fiber.App, method, path, auth string) int {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("request %s %s failed: %v", method, path, err)
	}
	return resp.StatusCode
}

func TestAPIKeyAuthDisabledWhenUnset(t *testing.T) {
	app := newAuthedApp(t, "")
	if got := doReq(t, app, "POST", "/openai/v1/chat/completions", ""); got != 200 {
		t.Fatalf("expected 200 without API_KEY, got %d", got)
	}
}

func TestAPIKeyAuthRejectsMissingAndWrongKey(t *testing.T) {
	app := newAuthedApp(t, "sekret")
	if got := doReq(t, app, "POST", "/openai/v1/chat/completions", ""); got != 401 {
		t.Fatalf("missing key: expected 401, got %d", got)
	}
	if got := doReq(t, app, "POST", "/openai/v1/chat/completions", "Bearer wrong"); got != 401 {
		t.Fatalf("wrong key: expected 401, got %d", got)
	}
	if got := doReq(t, app, "POST", "/openai/v1/chat/completions", "Basic sekret"); got != 401 {
		t.Fatalf("non-bearer: expected 401, got %d", got)
	}
}

func TestAPIKeyAuthAllowsCorrectKeyAndExemptions(t *testing.T) {
	app := newAuthedApp(t, "sekret")
	if got := doReq(t, app, "POST", "/openai/v1/chat/completions", "Bearer sekret"); got != 200 {
		t.Fatalf("valid key: expected 200, got %d", got)
	}
	if got := doReq(t, app, "GET", "/health", ""); got != 200 {
		t.Fatalf("health should be open, got %d", got)
	}
	if got := doReq(t, app, "POST", "/admin/cookies", ""); got != 200 {
		t.Fatalf("admin should bypass API key gate, got %d", got)
	}
	// OPTIONS must not be blocked by auth (real CORS middleware answers it
	// upstream of any route; here only assert it is not a 401).
	if got := doReq(t, app, "OPTIONS", "/openai/v1/chat/completions", ""); got == 401 {
		t.Fatalf("OPTIONS preflight must bypass auth, got %d", got)
	}
}
