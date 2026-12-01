package main

import (
	"database/sql"
	"time"

	"github.com/Harsh-karn/Go-Backend-Development-Task/config"
	"github.com/Harsh-karn/Go-Backend-Development-Task/internal/handler"
	"github.com/Harsh-karn/Go-Backend-Development-Task/internal/logger"
	"github.com/Harsh-karn/Go-Backend-Development-Task/internal/middleware"
	"github.com/Harsh-karn/Go-Backend-Development-Task/internal/repository"
	"github.com/Harsh-karn/Go-Backend-Development-Task/internal/routes"
	"github.com/Harsh-karn/Go-Backend-Development-Task/internal/service"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	_ "github.com/lib/pq"
	"go.uber.org/zap"
)

// genericErrorMessage maps a status code to the only error text clients ever
// see. Internal details (DB errors, stack traces, Fiber's own messages such
// as "Cannot GET /path") are logged server-side and never leave the server
// (OWASP A05, CWE-209).
func genericErrorMessage(status int) string {
	switch status {
	case fiber.StatusNotFound:
		return "not found"
	case fiber.StatusMethodNotAllowed:
		return "method not allowed"
	case fiber.StatusRequestEntityTooLarge:
		return "request too large"
	case fiber.StatusTooManyRequests:
		return "rate limit exceeded"
	case fiber.StatusBadRequest:
		return "bad request"
	case fiber.StatusUnauthorized:
		return "unauthorized"
	default:
		return "internal server error"
	}
}

func main() {
	// Initialize logger
	logger.InitLogger()
	defer logger.Sync()

	logger.Log.Info("Starting server...")

	// Load Config — fail fast if a required secret (DB_DSN, API_KEY) is
	// missing instead of starting with a default credential (OWASP A07).
	cfg, err := config.LoadConfig()
	if err != nil {
		logger.Log.Fatal("Invalid configuration", zap.Error(err))
	}

	// Connect to Database. The DSN itself is never logged (it carries a
	// password); only the outcome is.
	db, err := sql.Open("postgres", cfg.DBDSN)
	if err != nil {
		logger.Log.Fatal("Cannot connect to database", zap.Error(err))
	}
	if err = db.Ping(); err != nil {
		logger.Log.Fatal("Cannot ping database", zap.Error(err))
	}
	logger.Log.Info("Connected to PostgreSQL database successfully")

	// Initialize Repository, Service, and Handler
	userRepo := repository.NewUserRepository(db)
	userService := service.NewUserService(userRepo)
	userHandler := handler.NewUserHandler(userService)

	// Initialize Fiber App
	app := fiber.New(fiber.Config{
		// Reject bodies larger than 64 KiB at the server level (defence in
		// depth alongside middleware.BodySizeLimit).
		BodyLimit: middleware.MaxRequestBodyBytes,
		// Server timeouts (OWASP A05): bound how long a slow client can
		// hold a connection, mitigating slowloris-style exhaustion.
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			reqID, _ := c.Locals("requestid").(string)
			if reqID == "" {
				// The server-level BodyLimit can reject a request before
				// RequestLogger runs; mint an ID so the client still gets
				// a traceable request_id.
				reqID = uuid.New().String()
			}
			code := fiber.StatusInternalServerError
			if e, ok := err.(*fiber.Error); ok {
				code = e.Code
			}
			// Full detail goes to the server log only.
			logger.Log.Error("Fiber error",
				zap.String("request_id", reqID),
				zap.Int("status", code),
				zap.String("method", c.Method()),
				zap.String("path", c.Path()),
				zap.Error(err),
			)
			// Clients get a generic message + request ID — never err.Error().
			return c.Status(code).JSON(fiber.Map{
				"error":      genericErrorMessage(code),
				"request_id": reqID,
			})
		},
	})

	// Setup Routes
	routes.SetupRoutes(app, userHandler, cfg)

	// Start Server
	logger.Log.Info("Server listening on port " + cfg.Port)
	if err := app.Listen(":" + cfg.Port); err != nil {
		logger.Log.Fatal("Server failed", zap.Error(err))
	}
}
