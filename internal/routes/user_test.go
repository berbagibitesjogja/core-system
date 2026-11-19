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

func TestUserRoutes(t *testing.T) {
	pool := getTestPool(t)
	defer pool.Close()

	cfg := config.LoadConfig()
	cfg.AppConfig.RateLimit = 10000
	router := NewRouter(RouterConfig{
		Pool:   pool,
		Config: &cfg,
	})

	userID := uuid.New()
	userToken, err := auth.SignAccessToken(userID, "user@bbj.com", false, "", 0, true, cfg.AppConfig.JWTSecret, 15*time.Minute)
	if err != nil {
		t.Fatalf("failed to sign user token: %v", err)
	}

	tests := []struct {
		name   string
		method string
		path   string
	}{
		{"Get My Profile", http.MethodGet, "/api/v1/users/me"},
		{"Update My Profile", http.MethodPatch, "/api/v1/users/me"},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s %s %s", tt.name, tt.method, tt.path), func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			req.Header.Set("Authorization", "Bearer "+userToken)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			assertRouteMounted(t, rec, tt.method, tt.path)
		})
	}
}
