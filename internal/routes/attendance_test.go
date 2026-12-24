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

func TestAttendanceRoutes(t *testing.T) {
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

	coreStaffID := uuid.New()
	coreStaffToken, err := auth.SignAccessToken(coreStaffID, "core@bbj.com", true, "core", 1, false, cfg.AppConfig.JWTSecret, 15*time.Minute)
	if err != nil {
		t.Fatalf("failed to sign core staff token: %v", err)
	}

	tests := []struct {
		name   string
		method string
		path   string
		token  string
	}{
		{"List Hero Attendances (Ops)", http.MethodGet, "/api/v1/donations/00000000-0000-0000-0000-000000009999/attendances", opStaffToken},
		{"Mark Hero Attendance By Code (Ops)", http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/attendances/check-in-code", opStaffToken},
		{"Mark Hero Attendance (Ops)", http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/attendances/00000000-0000-0000-0000-000000009999", opStaffToken},
		{"List Staff Attendances (Core)", http.MethodGet, "/api/v1/donations/00000000-0000-0000-0000-000000009999/war-slots/1/attendances", coreStaffToken},
		{"Mark Staff Attendance (Core)", http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/war-slots/1/attendances/00000000-0000-0000-0000-000000009999", coreStaffToken},
		{"List User Bans (Core)", http.MethodGet, "/api/v1/users/00000000-0000-0000-0000-000000009999/bans", coreStaffToken},
		{"Create Manual Ban (Core)", http.MethodPost, "/api/v1/users/00000000-0000-0000-0000-000000009999/bans", coreStaffToken},
		{"Lift Ban (Core)", http.MethodPost, "/api/v1/bans/00000000-0000-0000-0000-000000009999/lift", coreStaffToken},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s %s %s", tt.name, tt.method, tt.path), func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			req.Header.Set("Authorization", "Bearer "+tt.token)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			assertRouteMounted(t, rec, tt.method, tt.path)
		})
	}
}
