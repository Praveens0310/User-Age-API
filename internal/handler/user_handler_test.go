package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Harsh-karn/Go-Backend-Development-Task/internal/logger"
	"github.com/Harsh-karn/Go-Backend-Development-Task/internal/middleware"
	"github.com/Harsh-karn/Go-Backend-Development-Task/internal/models"
	"github.com/Harsh-karn/Go-Backend-Development-Task/internal/service"
	"github.com/gofiber/fiber/v2"
)

func TestMain(m *testing.M) {
	logger.InitLogger()
	defer logger.Sync()
	m.Run()
}

// stubService implements service.UserService without touching a database.
type stubService struct{}

func (s *stubService) CreateUser(_ context.Context, req models.CreateUserRequest) (models.UserResponse, error) {
	return models.UserResponse{ID: 1, Name: req.Name, Dob: req.Dob}, nil
}
func (s *stubService) GetUser(_ context.Context, id int32) (models.UserResponse, error) {
	age := 36
	return models.UserResponse{ID: id, Name: "Alice", Dob: "1990-05-10", Age: &age}, nil
}
func (s *stubService) UpdateUser(_ context.Context, id int32, req models.UpdateUserRequest) (models.UserResponse, error) {
	return models.UserResponse{ID: id, Name: req.Name, Dob: req.Dob}, nil
}
func (s *stubService) DeleteUser(_ context.Context, _ int32) error { return nil }
func (s *stubService) ListUsers(_ context.Context, _, _ int32) ([]models.UserResponse, error) {
	return []models.UserResponse{}, nil
}

var _ service.UserService = (*stubService)(nil)

func testHandlerApp() *fiber.App {
	app := fiber.New()
	app.Use(middleware.RequestLogger())
	h := NewUserHandler(&stubService{})
	app.Post("/users", h.CreateUser)
	app.Get("/users/:id", h.GetUser)
	return app
}

func TestCreateUserRejectsNameOver100Chars(t *testing.T) {
	app := testHandlerApp()
	payload, _ := json.Marshal(map[string]string{
		"name": strings.Repeat("A", 101),
		"dob":  "1990-05-10",
	})
	req := httptest.NewRequest("POST", "/users", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != fiber.StatusBadRequest {
		t.Fatalf("101-char name: status = %d, want 400", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	// Generic message only — validator internals (field/tag) must not leak.
	if strings.Contains(string(body), "max") || strings.Contains(string(body), "CreateUserRequest") {
		t.Errorf("400 body leaks validation internals: %s", body)
	}
	if !strings.Contains(string(body), "Validation failed") {
		t.Errorf("400 body = %s, want generic 'Validation failed'", body)
	}
}

func TestCreateUserAcceptsNameAt100Chars(t *testing.T) {
	app := testHandlerApp()
	payload, _ := json.Marshal(map[string]string{
		"name": strings.Repeat("A", 100),
		"dob":  "1990-05-10",
	})
	req := httptest.NewRequest("POST", "/users", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != fiber.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("100-char name: status = %d, want 201 (body: %s)", resp.StatusCode, body)
	}
}

func TestCreateUserRejectsFutureDob(t *testing.T) {
	app := testHandlerApp()
	payload, _ := json.Marshal(map[string]string{"name": "Alice", "dob": "2999-01-01"})
	req := httptest.NewRequest("POST", "/users", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != fiber.StatusBadRequest {
		t.Fatalf("future dob: status = %d, want 400", resp.StatusCode)
	}
}

func TestErrorResponsesCarryRequestID(t *testing.T) {
	app := testHandlerApp()
	resp, err := app.Test(httptest.NewRequest("GET", "/users/abc", nil))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != fiber.StatusBadRequest {
		t.Fatalf("bad id: status = %d, want 400", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	var errResp models.ErrorResponse
	if err := json.Unmarshal(body, &errResp); err != nil {
		t.Fatalf("error body is not ErrorResponse JSON: %v (%s)", err, body)
	}
	if errResp.RequestID == "" {
		t.Errorf("error body %s has no request_id", body)
	}
}
