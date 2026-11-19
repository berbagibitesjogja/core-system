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

func TestFoodItemRoutes(t *testing.T) {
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
		{"List Food Items (Public)", http.MethodGet, "/api/v1/food-items", ""},
		{"Get Food Item By ID (Public)", http.MethodGet, "/api/v1/food-items/1", ""},
		{"Create Food Item (Ops)", http.MethodPost, "/api/v1/food-items", opStaffToken},
		{"Update Food Item (Ops)", http.MethodPatch, "/api/v1/food-items/1", opStaffToken},
		{"Delete Food Item (Ops)", http.MethodDelete, "/api/v1/food-items/1", opStaffToken},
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
