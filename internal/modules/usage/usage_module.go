package usage

import (
	"github.com/gofiber/fiber/v3"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

var Module = fx.Options(
	fx.Provide(NewStoreFromEnv),
	fx.Provide(NewController),
	fx.Invoke(RegisterRoutes),
)

// NewStoreFromEnv builds the store at its default path — inside the
// persistent .cookies volume in deployment.
func NewStoreFromEnv(log *zap.Logger) *Store {
	return NewStore(DefaultPath(), log)
}

func RegisterRoutes(app *fiber.App, c *Controller) {
	c.Register(app)
}
