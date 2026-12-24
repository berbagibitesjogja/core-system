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

func TestHeroRoutes(t *testing.T) {
	pool := getTestPool(t)
	defer pool.Close()

	cfg := config.LoadConfig()
	cfg.AppConfig.RateLimit = 10000
	router := NewRouter(RouterConfig{
		Pool:   pool,
		Config: &cfg,
	})

	heroID := uuid.New()
	heroToken, err := auth.SignAccessToken(heroID, "hero@bbj.com", false, "", 0, true, cfg.AppConfig.JWTSecret, 15*time.Minute)
	if err != nil {
		t.Fatalf("failed to sign hero token: %v", err)
	}

	staffID := uuid.New()
	staffToken, err := auth.SignAccessToken(staffID, "staff@bbj.com", true, "staff", 1, false, cfg.AppConfig.JWTSecret, 15*time.Minute)
	if err != nil {
		t.Fatalf("failed to sign staff token: %v", err)
	}

	tests := []struct {
		name   string
		method string
		path   string
		token  string
	}{
		{"Become Hero (Auth)", http.MethodPost, "/api/v1/heroes/me", heroToken},
		{"Get My Hero Profile (Hero)", http.MethodGet, "/api/v1/heroes/me", heroToken},
		{"List Hero Categories (Staff)", http.MethodGet, "/api/v1/heroes/00000000-0000-0000-0000-000000009999/categories", staffToken},
		{"Add Hero Category (Staff)", http.MethodPost, "/api/v1/heroes/00000000-0000-0000-0000-000000009999/categories", staffToken},
		{"Remove Hero Category (Staff)", http.MethodDelete, "/api/v1/heroes/00000000-0000-0000-0000-000000009999/categories/00000000-0000-0000-0000-000000009999", staffToken},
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
