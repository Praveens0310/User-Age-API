package middleware

import (
	"crypto/subtle"
	"time"

	"github.com/Harsh-karn/Go-Backend-Development-Task/internal/logger"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// RequestLogger middleware injects request ID and logs duration
func RequestLogger() fiber.Handler {
	return func(c *fiber.Ctx) error {
		start := time.Now()

		reqID := c.Get("X-Request-ID")
		if reqID == "" {
			reqID = uuid.New().String()
		}

		c.Set("X-Request-ID", reqID)

		// Add request ID to locals so it could potentially be extracted by handlers if needed
		c.Locals("requestid", reqID)

		err := c.Next()

		duration := time.Since(start)

		logger.Log.Info("HTTP Request",
			zap.String("request_id", reqID),
			zap.String("method", c.Method()),
			zap.String("path", c.Path()),
			zap.Int("status", c.Response().StatusCode()),
			zap.Duration("duration", duration),
		)

		return err
	}
}

// SecurityHeaders sets Helmet-style response headers (OWASP A05:2021 —
// Security Misconfiguration). Applied globally so every response, including
// errors, carries them.
func SecurityHeaders() fiber.Handler {
	return func(c *fiber.Ctx) error {
		// Prevent MIME sniffing: browsers must honour the declared Content-Type.
		c.Set("X-Content-Type-Options", "nosniff")
		// Block clickjacking: the API must never be framed.
		c.Set("X-Frame-Options", "DENY")
		// Legacy XSS filter: enable blocking mode, no reporting endpoint.
		c.Set("X-XSS-Protection", "1; mode=block")
		// Only send the origin (not the full URL) as referrer on cross-origin requests.
		c.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		// Restrict powerful browser features the API never needs.
		c.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		// Restrict resource loading to same-origin; this is an API, so no
		// scripts, styles or plugins are ever served.
		c.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		// Enforce HTTPS for one year once the API is served over TLS.
		// Harmless on plain HTTP (browsers simply ignore it there).
		c.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		return c.Next()
	}
}

// APIKeyAuth enforces API-key authentication (OWASP A01:2021 — Broken Access
// Control). Clients send the key in the X-API-Key header. The comparison is
// constant-time (crypto/subtle) so response timing does not leak how many
// leading characters of a guessed key were correct. A missing or wrong key
// gets a generic 401; the expected key is never logged or returned.
func APIKeyAuth(expectedKey string) fiber.Handler {
	expected := []byte(expectedKey)
	return func(c *fiber.Ctx) error {
		given := []byte(c.Get("X-API-Key"))
		// subtle.ConstantTimeCompare returns 0 on length mismatch too, so
		// a missing header and a wrong key are indistinguishable to callers.
		if subtle.ConstantTimeCompare(given, expected) != 1 {
			reqID, _ := c.Locals("requestid").(string)
			logger.Log.Warn("Unauthorized request",
				zap.String("request_id", reqID),
				zap.String("method", c.Method()),
				zap.String("path", c.Path()),
				zap.String("ip", c.IP()),
			)
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error":      "unauthorized",
				"request_id": reqID,
			})
		}
		return c.Next()
	}
}

// MaxRequestBodyBytes caps request bodies (OWASP A04:2021 — Insecure Design /
// resource exhaustion). Fiber's server-level BodyLimit enforces this for
// real network traffic; this middleware enforces the same cap from the
// Content-Length header so oversized bodies are rejected with a clean 413
// even before the body is parsed.
const MaxRequestBodyBytes = 64 * 1024 // 64 KiB: far above any valid user payload

func BodySizeLimit(maxBytes int64) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if n := c.Request().Header.ContentLength(); n > int(maxBytes) {
			reqID, _ := c.Locals("requestid").(string)
			logger.Log.Warn("Request body too large",
				zap.String("request_id", reqID),
				zap.Int("content_length", n),
				zap.String("path", c.Path()),
			)
			return c.Status(fiber.StatusRequestEntityTooLarge).JSON(fiber.Map{
				"error":      "request too large",
				"request_id": reqID,
			})
		}
		return c.Next()
	}
}
