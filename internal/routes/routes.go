package routes

import (
	"time"

	"github.com/Harsh-karn/Go-Backend-Development-Task/config"
	"github.com/Harsh-karn/Go-Backend-Development-Task/internal/handler"
	"github.com/Harsh-karn/Go-Backend-Development-Task/internal/middleware"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
)

func SetupRoutes(app *fiber.App, userHandler *handler.UserHandler, cfg config.Config) {
	// Global middleware, in order:
	// 1. RequestLogger — assigns the X-Request-ID used by every later
	//    middleware/handler for tracing (and for generic error responses).
	app.Use(middleware.RequestLogger())
	// 2. SecurityHeaders — Helmet-style headers on every response.
	app.Use(middleware.SecurityHeaders())
	// 3. BodySizeLimit — reject oversized bodies before parsing.
	app.Use(middleware.BodySizeLimit(middleware.MaxRequestBodyBytes))
	// 4. Rate limiting (OWASP A07/A04) — per-IP budget of cfg.RateLimitRPM
	//    requests per minute, env-configurable via RATE_LIMIT_RPM.
	//    Applied before auth so unauthenticated floods are limited too.
	app.Use(limiter.New(limiter.Config{
		Max:        cfg.RateLimitRPM,
		Expiration: time.Minute,
		LimitReached: func(c *fiber.Ctx) error {
			reqID, _ := c.Locals("requestid").(string)
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error":      "rate limit exceeded",
				"request_id": reqID,
			})
		},
	}))

	// API Group — all endpoints require a valid X-API-Key (OWASP A01).
	api := app.Group("/users", middleware.APIKeyAuth(cfg.APIKey))

	api.Post("/", userHandler.CreateUser)
	api.Get("/", userHandler.ListUsers)
	api.Get("/:id", userHandler.GetUser)
	api.Put("/:id", userHandler.UpdateUser)
	api.Delete("/:id", userHandler.DeleteUser)
}
