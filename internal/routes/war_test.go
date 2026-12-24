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

func TestWarRoutes(t *testing.T) {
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
		// Hero War
		{"Claim Donation (Hero)", http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/claim", heroToken},
		{"Cancel Claim (Hero)", http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/cancel-claim", heroToken},
		{"Hero Self Check-In (Hero)", http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/check-in", heroToken},
		{"List Reservations (Hero)", http.MethodGet, "/api/v1/heroes/me/reservations", heroToken},

		// Staff War
		{"Configure War Slots (Ops)", http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/war-slots", opStaffToken},
		{"List War Slots (Staff)", http.MethodGet, "/api/v1/donations/00000000-0000-0000-0000-000000009999/war-slots", staffToken},
		{"Update War Slot (Ops)", http.MethodPatch, "/api/v1/donations/00000000-0000-0000-0000-000000009999/war-slots/1", opStaffToken},
		{"Delete War Slot (Ops)", http.MethodDelete, "/api/v1/donations/00000000-0000-0000-0000-000000009999/war-slots/1", opStaffToken},
		{"Claim Staff Slot (Staff)", http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/war-slots/1/claim", staffToken},
		{"Cancel Staff Slot (Staff)", http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/war-slots/1/cancel", staffToken},
		{"Staff Self Check-In (Staff)", http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/war-slots/1/check-in", staffToken},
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
