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

func TestReimbursementRoutes(t *testing.T) {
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

	tests := []struct {
		name   string
		method string
		path   string
	}{
		{"Create Reimbursement", http.MethodPost, "/api/v1/reimbursements"},
		{"List Reimbursements", http.MethodGet, "/api/v1/reimbursements"},
		{"Get Reimbursement Stats", http.MethodGet, "/api/v1/reimbursements/stats"},
		{"Get Reimbursement", http.MethodGet, "/api/v1/reimbursements/00000000-0000-0000-0000-000000009999"},
		{"Update Reimbursement", http.MethodPatch, "/api/v1/reimbursements/00000000-0000-0000-0000-000000009999"},
		{"Delete Reimbursement", http.MethodDelete, "/api/v1/reimbursements/00000000-0000-0000-0000-000000009999"},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s %s %s", tt.name, tt.method, tt.path), func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			req.Header.Set("Authorization", "Bearer "+staffToken)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			assertRouteMounted(t, rec, tt.method, tt.path)
		})
	}
}
