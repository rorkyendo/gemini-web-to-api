package server

import (
	"crypto/subtle"
	"strings"

	"gemini-web-to-api/internal/commons/configs"

	"github.com/gofiber/fiber/v3"
	"go.uber.org/zap"
)

// NewAPIKeyAuth returns a middleware that requires
// "Authorization: Bearer <API_KEY>" on API routes when cfg.Server.APIKey is
// set, and nil (disabled) otherwise.
//
// Exempt paths: /health (probes and uptime checks), /admin/* (the cookie
// admin endpoint already enforces GEMINI_COOKIE_API_KEY), and every OPTIONS
// preflight so CORS keeps working for browser clients.
func NewAPIKeyAuth(cfg *configs.Config, log *zap.Logger) fiber.Handler {
	key := strings.TrimSpace(cfg.Server.APIKey)
	if key == "" {
		return nil
	}
	keyBytes := []byte(key)
	return func(c fiber.Ctx) error {
		if c.Method() == fiber.MethodOptions {
			return c.Next()
		}
		path := c.Path()
		if path == "/health" || strings.HasPrefix(path, "/admin/") {
			return c.Next()
		}
		if token, ok := bearerToken(c.Get("Authorization")); ok &&
			subtle.ConstantTimeCompare([]byte(token), keyBytes) == 1 {
			return c.Next()
		}
		log.Info("Rejected request without valid API key",
			zap.String("remote_ip", c.IP()), zap.String("path", path))
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error":   "unauthorized",
			"message": "missing or invalid API key",
		})
	}
}

func bearerToken(header string) (string, bool) {
	scheme, token, ok := strings.Cut(strings.TrimSpace(header), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	return token, token != ""
}
