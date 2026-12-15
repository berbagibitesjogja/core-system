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

func TestInvitationRoutes(t *testing.T) {
	pool := getTestPool(t)
	defer pool.Close()

	cfg := config.LoadConfig()
	cfg.AppConfig.RateLimit = 10000
	router := NewRouter(RouterConfig{
		Pool:   pool,
		Config: &cfg,
	})

	staffID := uuid.New()
	staffToken, err := auth.SignAccessToken(staffID, "staff@bbj.com", true, "staff", 1, false, cfg.AppConfig.JWTSecret, 15*time.Minute)
	if err != nil {
		t.Fatalf("failed to sign staff token: %v", err)
	}

	userID := uuid.New()
	userToken, err := auth.SignAccessToken(userID, "user@bbj.com", false, "", 0, false, cfg.AppConfig.JWTSecret, 15*time.Minute)
	if err != nil {
		t.Fatalf("failed to sign user token: %v", err)
	}

	tests := []struct {
		name   string
		method string
		path   string
		token  string
	}{
		{"Validate Invitation (Public)", http.MethodGet, "/api/v1/invitations/validate", ""},
		{"Create Invitation (Staff)", http.MethodPost, "/api/v1/invitations", staffToken},
		{"Accept Invitation (Auth)", http.MethodPost, "/api/v1/invitations/accept", userToken},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s %s %s", tt.name, tt.method, tt.path), func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			if tt.token != "" {
				req.Header.Set("Authorization", "Bearer "+tt.token)
			}
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			assertRouteMounted(t, rec, tt.method, tt.path)
		})
	}
}
