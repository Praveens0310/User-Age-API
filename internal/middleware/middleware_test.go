package middleware

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Harsh-karn/Go-Backend-Development-Task/internal/logger"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
)

func TestMain(m *testing.M) {
	logger.InitLogger()
	defer logger.Sync()
	m.Run()
}

func testApp(handlers ...fiber.Handler) *fiber.App {
	app := fiber.New()
	app.Use(RequestLogger())
	for _, h := range handlers {
		app.Use(h)
	}
	app.Get("/ping", func(c *fiber.Ctx) error { return c.SendString("pong") })
	app.Post("/ping", func(c *fiber.Ctx) error { return c.SendString("pong") })
	return app
}

func TestAPIKeyAuth(t *testing.T) {
	app := testApp(APIKeyAuth("s3cret-key"))

	// No key -> 401, generic body, no hint about the expected key.
	resp, err := app.Test(httptest.NewRequest("GET", "/ping", nil))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != fiber.StatusUnauthorized {
		t.Errorf("no key: status = %d, want 401", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if strings.Contains(string(body), "s3cret") {
		t.Errorf("401 body leaks the key: %s", body)
	}
	if !strings.Contains(string(body), "unauthorized") {
		t.Errorf("401 body = %s, want generic 'unauthorized'", body)
	}

	// Wrong key -> 401.
	req := httptest.NewRequest("GET", "/ping", nil)
	req.Header.Set("X-API-Key", "wrong-key")
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != fiber.StatusUnauthorized {
		t.Errorf("wrong key: status = %d, want 401", resp.StatusCode)
	}

	// Right key -> 200.
	req = httptest.NewRequest("GET", "/ping", nil)
	req.Header.Set("X-API-Key", "s3cret-key")
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != fiber.StatusOK {
		t.Errorf("right key: status = %d, want 200", resp.StatusCode)
	}
}

func TestSecurityHeaders(t *testing.T) {
	app := testApp(SecurityHeaders())
	resp, err := app.Test(httptest.NewRequest("GET", "/ping", nil))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"X-Content-Type-Options":  "nosniff",
		"X-Frame-Options":         "DENY",
		"X-XSS-Protection":        "1; mode=block",
		"Referrer-Policy":         "strict-origin-when-cross-origin",
		"Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'",
	}
	for header, expected := range want {
		if got := resp.Header.Get(header); got != expected {
			t.Errorf("%s = %q, want %q", header, got, expected)
		}
	}
}

func TestBodySizeLimit(t *testing.T) {
	app := testApp(BodySizeLimit(1024))
	big := strings.NewReader(strings.Repeat("x", 2048))
	req := httptest.NewRequest("POST", "/ping", big)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != fiber.StatusRequestEntityTooLarge {
		t.Errorf("oversized body: status = %d, want 413", resp.StatusCode)
	}

	small := strings.NewReader(strings.Repeat("x", 100))
	req = httptest.NewRequest("POST", "/ping", small)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != fiber.StatusOK {
		t.Errorf("small body: status = %d, want 200", resp.StatusCode)
	}
}

func TestRateLimiterTrips(t *testing.T) {
	app := fiber.New()
	app.Use(limiter.New(limiter.Config{
		Max:        2,
		Expiration: time.Minute,
		LimitReached: func(c *fiber.Ctx) error {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{"error": "rate limit exceeded"})
		},
	}))
	app.Get("/ping", func(c *fiber.Ctx) error { return c.SendString("pong") })

	for i := 1; i <= 3; i++ {
		resp, err := app.Test(httptest.NewRequest("GET", "/ping", nil))
		if err != nil {
			t.Fatal(err)
		}
		want := fiber.StatusOK
		if i == 3 {
			want = fiber.StatusTooManyRequests
		}
		if resp.StatusCode != want {
			t.Errorf("request %d: status = %d, want %d", i, resp.StatusCode, want)
		}
	}
}
