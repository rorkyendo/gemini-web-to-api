package usage

import (
	"crypto/subtle"
	"strconv"
	"strings"

	"gemini-web-to-api/internal/commons/configs"

	"github.com/gofiber/fiber/v3"
	"go.uber.org/zap"
)

// Controller serves the read-only usage endpoints. They share the cookie
// admin key: the data is operational, not secret, but it does reveal which
// models are used and when, so it is not public either.
type Controller struct {
	store  *Store
	apiKey string
	log    *zap.Logger
}

func NewController(store *Store, cfg *configs.Config, log *zap.Logger) *Controller {
	return &Controller{
		store:  store,
		apiKey: strings.TrimSpace(cfg.Gemini.CookieAPIKey),
		log:    log,
	}
}

func (h *Controller) enabled() bool { return h.apiKey != "" }

// Register mounts the endpoints when the cookie admin key is configured —
// the same condition that enables /admin/cookies.
func (h *Controller) Register(app *fiber.App) {
	if !h.enabled() {
		return
	}
	app.Get("/admin/usage/summary", h.HandleSummary)
	app.Get("/admin/usage/requests", h.HandleRecent)
	h.log.Info("Usage endpoints enabled", zap.String("path", "/admin/usage"))
}

// HandleSummary answers GET /admin/usage/summary.
func (h *Controller) HandleSummary(c fiber.Ctx) error {
	if !h.authorize(c) {
		return nil
	}
	return c.Status(fiber.StatusOK).JSON(h.store.Summary())
}

// HandleRecent answers GET /admin/usage/requests?limit=N (default 50, max 500).
func (h *Controller) HandleRecent(c fiber.Ctx) error {
	if !h.authorize(c) {
		return nil
	}
	limit := 50
	if raw := c.Query("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			limit = n
		}
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"requests": h.store.Recent(limit),
	})
}

// authorize enforces the bearer token with a constant-time comparison.
func (h *Controller) authorize(c fiber.Ctx) bool {
	header := c.Get("Authorization")
	scheme, token, ok := strings.Cut(strings.TrimSpace(header), " ")
	if ok && strings.EqualFold(scheme, "Bearer") && token != "" {
		if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(token)), []byte(h.apiKey)) == 1 {
			return true
		}
	}
	h.log.Info("Rejected unauthenticated usage admin request", zap.String("remote_ip", c.IP()))
	_ = c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "unauthorized"})
	return false
}
