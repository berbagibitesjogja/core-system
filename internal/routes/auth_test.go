package routes

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/berbagibitesjogja/core-system/internal/auth"
	"github.com/berbagibitesjogja/core-system/internal/config"
	"github.com/google/uuid"
)

// TestAuthRoutes verifies that all Auth endpoints are correctly registered and mapped in the router.
func TestAuthRoutes(t *testing.T) {
	pool := getTestPool(t)
	defer pool.Close()

	cfg := config.LoadConfig()
	cfg.AppConfig.RateLimit = 10000
	router := NewRouter(RouterConfig{
		Pool:   pool,
		Config: &cfg,
	})

	// Generate a valid access token for testing authenticated endpoints (e.g. POST /auth/logout)
	userID := uuid.New()
	validToken, err := auth.SignAccessToken(userID, "user.test@example.com", false, "", 0, false, cfg.AppConfig.JWTSecret, 15*time.Minute)
	if err != nil {
		t.Fatalf("failed to sign access token: %v", err)
	}

	t.Run("Public endpoints return 400 Bad Request or redirect instead of 404 (verifying route registration)", func(t *testing.T) {
		publicEndpoints := []struct {
			name   string
			method string
			path   string
		}{
			{"Auth Register", http.MethodPost, "/api/v1/auth/register"},
			{"Auth Login", http.MethodPost, "/api/v1/auth/login"},
			{"Auth Refresh Token", http.MethodPost, "/api/v1/auth/refresh"},
			{"Hero Register", http.MethodPost, "/api/v1/heroes/register"},
			{"Hero Verify Email", http.MethodPost, "/api/v1/heroes/verify-email"},
			{"Hero Resend Verification", http.MethodPost, "/api/v1/heroes/resend-verification"},
			{"Google OAuth Login", http.MethodGet, "/api/v1/auth/google/login"},
		}

		for _, ep := range publicEndpoints {
			t.Run(fmt.Sprintf("%s (%s %s)", ep.name, ep.method, ep.path), func(t *testing.T) {
				req := httptest.NewRequest(ep.method, ep.path, nil)
				rec := httptest.NewRecorder()

				router.ServeHTTP(rec, req)

				assertRouteMounted(t, rec, ep.method, ep.path)
			})
		}
	})

	t.Run("Authenticated endpoint POST /api/v1/auth/logout rejects missing token with 401 Unauthorized", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Errorf("expected 401 Unauthorized on logout without token, got %d", rec.Code)
		}
	})

	t.Run("Authenticated endpoint POST /api/v1/auth/logout accepts valid token and executes handler", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
		req.Header.Set("Authorization", "Bearer "+validToken)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		assertRouteMounted(t, rec, http.MethodPost, "/api/v1/auth/logout")
	})
}
