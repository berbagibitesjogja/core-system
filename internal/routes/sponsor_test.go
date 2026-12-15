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

func TestSponsorRoutes(t *testing.T) {
	pool := getTestPool(t)
	defer pool.Close()

	cfg := config.LoadConfig()
	cfg.AppConfig.RateLimit = 10000
	router := NewRouter(RouterConfig{
		Pool:   pool,
		Config: &cfg,
	})

	opStaffID := uuid.New()
	opStaffToken, err := auth.SignAccessToken(opStaffID, "ops@bbj.com", true, "staff", 3, false, cfg.AppConfig.JWTSecret, 15*time.Minute)
	if err != nil {
		t.Fatalf("failed to sign ops staff token: %v", err)
	}

	tests := []struct {
		name   string
		method string
		path   string
		token  string
	}{
		{"List Sponsors (OptionalAuth)", http.MethodGet, "/api/v1/sponsors", ""},
		{"Get Sponsor By ID (OptionalAuth)", http.MethodGet, "/api/v1/sponsors/00000000-0000-0000-0000-000000009999", ""},
		{"Get Sponsor Stats (Staff)", http.MethodGet, "/api/v1/sponsors/00000000-0000-0000-0000-000000009999/stats", opStaffToken},
		{"Create Sponsor (Ops)", http.MethodPost, "/api/v1/sponsors", opStaffToken},
		{"Update Sponsor (Ops)", http.MethodPatch, "/api/v1/sponsors/00000000-0000-0000-0000-000000009999", opStaffToken},
		{"Delete Sponsor (Ops)", http.MethodDelete, "/api/v1/sponsors/00000000-0000-0000-0000-000000009999", opStaffToken},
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
