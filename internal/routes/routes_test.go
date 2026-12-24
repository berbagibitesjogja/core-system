package routes

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/berbagibitesjogja/core-system/internal/auth"
	"github.com/berbagibitesjogja/core-system/internal/config"
	"github.com/berbagibitesjogja/core-system/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func getTestPool(t *testing.T) *pgxpool.Pool {
	cfg := config.LoadConfig()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	pool, err := database.NewPool(ctx, &cfg.DBConfig)
	if err != nil {
		t.Skipf("skipping test: database not reachable: %v", err)
	}
	return pool
}

// assertRouteMounted verifies that an endpoint reached the router and was dispatched to a handler
// rather than being unmapped by the standard library http.ServeMux (which returns a raw 404 "404 page not found\n").
// If the handler ran and returned a domain 404 JSON envelope (e.g. "Donation not found"), it proves the route was mounted!
func assertRouteMounted(t *testing.T, rec *httptest.ResponseRecorder, method, path string) {
	t.Helper()
	ct := rec.Header().Get("Content-Type")
	// Standard library ServeMux returns 404 with text/plain ("404 page not found\n") when unmapped.
	// Any JSON response (even domain 404/400) indicates the route matched and executed our middleware/handler.
	if rec.Code == http.StatusNotFound && !strings.Contains(ct, "application/json") {
		t.Errorf("route %s %s was not mounted in router (received unmapped 404 from ServeMux)", method, path)
	}
}

type SecurityTier int

const (
	TierPublic SecurityTier = iota
	TierAuthOnly
	TierHeroOnly
	TierStaffOnly
	TierOperationalOnly
	TierCoreOnly
	TierSuperAdminOnly
)

type RouteEndpoint struct {
	Method string
	Path   string
	Tier   SecurityTier
}

func TestActorBoundariesInRoutes(t *testing.T) {
	pool := getTestPool(t)
	defer pool.Close()

	cfg := config.LoadConfig()
	cfg.AppConfig.RateLimit = 10000
	router := NewRouter(RouterConfig{
		Pool:   pool,
		Config: &cfg,
	})

	// Generate actor tokens
	// 1. Hero access token (is_staff = false, is_hero = true)
	heroID := uuid.New()
	heroToken, err := auth.SignAccessToken(heroID, "hero.test@example.com", false, "", 0, true, cfg.AppConfig.JWTSecret, 15*time.Minute)
	if err != nil {
		t.Fatalf("failed to sign hero token: %v", err)
	}

	// 2. Regular Authenticated User (is_staff = false, is_hero = false)
	regularUserID := uuid.New()
	regularUserToken, err := auth.SignAccessToken(regularUserID, "user.test@example.com", false, "", 0, false, cfg.AppConfig.JWTSecret, 15*time.Minute)
	if err != nil {
		t.Fatalf("failed to sign regular user token: %v", err)
	}

	// 3. IT staff token (division_id = 1, is_staff = true, role = "staff")
	itStaffID := uuid.New()
	itStaffToken, err := auth.SignAccessToken(itStaffID, "it.test@berbagibitesjogja.com", true, "staff", 1, false, cfg.AppConfig.JWTSecret, 15*time.Minute)
	if err != nil {
		t.Fatalf("failed to sign IT staff token: %v", err)
	}

	// 4. Operational staff token (division_id = 3, is_staff = true, role = "staff")
	opStaffID := uuid.New()
	opStaffToken, err := auth.SignAccessToken(opStaffID, "ops.test@berbagibitesjogja.com", true, "staff", 3, false, cfg.AppConfig.JWTSecret, 15*time.Minute)
	if err != nil {
		t.Fatalf("failed to sign operational staff token: %v", err)
	}

	// 5. Core staff token (division_id = 1, is_staff = true, role = "core")
	coreStaffID := uuid.New()
	coreStaffToken, err := auth.SignAccessToken(coreStaffID, "core.test@berbagibitesjogja.com", true, "core", 1, false, cfg.AppConfig.JWTSecret, 15*time.Minute)
	if err != nil {
		t.Fatalf("failed to sign core staff token: %v", err)
	}

	// 6. Super Admin token (is_staff = true, role = "super")
	superAdminID := uuid.New()
	superAdminToken, err := auth.SignAccessToken(superAdminID, "super.test@berbagibitesjogja.com", true, "super", 1, false, cfg.AppConfig.JWTSecret, 15*time.Minute)
	if err != nil {
		t.Fatalf("failed to sign super admin token: %v", err)
	}

	// Comprehensive endpoints list across all 13 sub-router modules
	endpoints := []RouteEndpoint{
		// Base / Health Check
		{http.MethodGet, "/health", TierPublic},
		{http.MethodGet, "/api/v1", TierPublic},

		// Auth & Hero Verification (auth.go)
		{http.MethodPost, "/api/v1/auth/register", TierPublic},
		{http.MethodPost, "/api/v1/auth/login", TierPublic},
		{http.MethodPost, "/api/v1/auth/refresh", TierPublic},
		{http.MethodPost, "/api/v1/heroes/register", TierPublic},
		{http.MethodPost, "/api/v1/heroes/verify-email", TierPublic},
		{http.MethodPost, "/api/v1/heroes/resend-verification", TierPublic},
		{http.MethodGet, "/api/v1/auth/google/login", TierPublic},
		{http.MethodGet, "/api/v1/auth/google/callback", TierPublic},
		{http.MethodPost, "/api/v1/auth/logout", TierAuthOnly},

		// Invitations (invitation.go)
		{http.MethodGet, "/api/v1/invitations/validate", TierPublic},
		{http.MethodPost, "/api/v1/invitations", TierStaffOnly},
		{http.MethodPost, "/api/v1/invitations/accept", TierAuthOnly},

		// Hero Profile & Categories (hero.go)
		{http.MethodPost, "/api/v1/heroes/me", TierAuthOnly},
		{http.MethodGet, "/api/v1/heroes/me", TierHeroOnly},
		{http.MethodGet, "/api/v1/heroes/00000000-0000-0000-0000-000000009999/categories", TierStaffOnly},
		{http.MethodPost, "/api/v1/heroes/00000000-0000-0000-0000-000000009999/categories", TierStaffOnly},
		{http.MethodDelete, "/api/v1/heroes/00000000-0000-0000-0000-000000009999/categories/00000000-0000-0000-0000-000000009999", TierStaffOnly},

		// Staff Management (staff.go)
		{http.MethodGet, "/api/v1/staff", TierStaffOnly},
		{http.MethodGet, "/api/v1/staff/stats", TierStaffOnly},
		{http.MethodGet, "/api/v1/staff/00000000-0000-0000-0000-000000009999", TierStaffOnly},
		{http.MethodPatch, "/api/v1/staff/me", TierStaffOnly},
		{http.MethodDelete, "/api/v1/staff/me", TierStaffOnly},
		{http.MethodPatch, "/api/v1/staff/00000000-0000-0000-0000-000000009999", TierStaffOnly},
		{http.MethodDelete, "/api/v1/staff/00000000-0000-0000-0000-000000009999", TierSuperAdminOnly}, // KickStaff explicitly requires Super Admin

		// User Self-Profile (user.go)
		{http.MethodGet, "/api/v1/users/me", TierAuthOnly},
		{http.MethodPatch, "/api/v1/users/me", TierAuthOnly},

		// Divisions (division.go)
		{http.MethodGet, "/api/v1/divisions", TierStaffOnly},

		// Sponsors (sponsor.go)
		{http.MethodGet, "/api/v1/sponsors", TierPublic}, // OptionalAuth allows unauthenticated
		{http.MethodGet, "/api/v1/sponsors/00000000-0000-0000-0000-000000009999", TierPublic},
		{http.MethodGet, "/api/v1/sponsors/00000000-0000-0000-0000-000000009999/stats", TierStaffOnly},
		{http.MethodPost, "/api/v1/sponsors", TierOperationalOnly},
		{http.MethodPatch, "/api/v1/sponsors/00000000-0000-0000-0000-000000009999", TierOperationalOnly},
		{http.MethodDelete, "/api/v1/sponsors/00000000-0000-0000-0000-000000009999", TierOperationalOnly},

		// Food Items (foodItem.go)
		{http.MethodGet, "/api/v1/food-items", TierPublic},
		{http.MethodGet, "/api/v1/food-items/1", TierPublic},
		{http.MethodPost, "/api/v1/food-items", TierOperationalOnly},
		{http.MethodPatch, "/api/v1/food-items/1", TierOperationalOnly},
		{http.MethodDelete, "/api/v1/food-items/1", TierOperationalOnly},

		// Beneficiary Categories (beneficiaryCategories.go)
		{http.MethodGet, "/api/v1/beneficiary-categories", TierPublic},
		{http.MethodGet, "/api/v1/beneficiary-categories/00000000-0000-0000-0000-000000009999", TierPublic},
		{http.MethodPost, "/api/v1/beneficiary-categories", TierStaffOnly},
		{http.MethodPatch, "/api/v1/beneficiary-categories/00000000-0000-0000-0000-000000009999", TierStaffOnly},
		{http.MethodDelete, "/api/v1/beneficiary-categories/00000000-0000-0000-0000-000000009999", TierStaffOnly},

		// Reimbursements (reimbursement.go)
		{http.MethodPost, "/api/v1/reimbursements", TierStaffOnly},
		{http.MethodGet, "/api/v1/reimbursements", TierStaffOnly},
		{http.MethodGet, "/api/v1/reimbursements/stats", TierStaffOnly},
		{http.MethodGet, "/api/v1/reimbursements/00000000-0000-0000-0000-000000009999", TierStaffOnly},
		{http.MethodPatch, "/api/v1/reimbursements/00000000-0000-0000-0000-000000009999", TierStaffOnly},
		{http.MethodDelete, "/api/v1/reimbursements/00000000-0000-0000-0000-000000009999", TierStaffOnly},

		// Donations & Donation Lifecycles (donation.go)
		{http.MethodGet, "/api/v1/donations", TierPublic},
		{http.MethodGet, "/api/v1/donations/stats", TierPublic},
		{http.MethodGet, "/api/v1/donations/00000000-0000-0000-0000-000000009999", TierPublic},
		{http.MethodPost, "/api/v1/donations", TierOperationalOnly},
		{http.MethodPatch, "/api/v1/donations/00000000-0000-0000-0000-000000009999", TierOperationalOnly},
		{http.MethodDelete, "/api/v1/donations/00000000-0000-0000-0000-000000009999", TierOperationalOnly},
		{http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/publish", TierOperationalOnly},
		{http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/close", TierOperationalOnly},
		{http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/reopen", TierOperationalOnly},
		{http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/complete", TierOperationalOnly},
		{http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/cancel", TierOperationalOnly},

		// Hero War (war.go)
		{http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/claim", TierHeroOnly},
		{http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/cancel-claim", TierHeroOnly},
		{http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/check-in", TierHeroOnly},
		{http.MethodGet, "/api/v1/heroes/me/reservations", TierHeroOnly},

		// Staff War (war.go)
		{http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/war-slots", TierOperationalOnly},
		{http.MethodGet, "/api/v1/donations/00000000-0000-0000-0000-000000009999/war-slots", TierStaffOnly},
		{http.MethodPatch, "/api/v1/donations/00000000-0000-0000-0000-000000009999/war-slots/1", TierOperationalOnly},
		{http.MethodDelete, "/api/v1/donations/00000000-0000-0000-0000-000000009999/war-slots/1", TierOperationalOnly},
		{http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/war-slots/1/cancel", TierStaffOnly},
		{http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/war-slots/1/check-in", TierStaffOnly},

		// Attendance & Bans (attendance.go)
		{http.MethodGet, "/api/v1/donations/00000000-0000-0000-0000-000000009999/attendances", TierOperationalOnly},
		{http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/attendances/check-in-code", TierOperationalOnly},
		{http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/attendances/00000000-0000-0000-0000-000000009999", TierOperationalOnly},
		{http.MethodGet, "/api/v1/donations/00000000-0000-0000-0000-000000009999/war-slots/1/attendances", TierCoreOnly},
		{http.MethodPost, "/api/v1/donations/00000000-0000-0000-0000-000000009999/war-slots/1/attendances/00000000-0000-0000-0000-000000009999", TierCoreOnly},
		{http.MethodGet, "/api/v1/users/00000000-0000-0000-0000-000000009999/bans", TierCoreOnly},
		{http.MethodPost, "/api/v1/users/00000000-0000-0000-0000-000000009999/bans", TierCoreOnly},
		{http.MethodPost, "/api/v1/bans/00000000-0000-0000-0000-000000009999/lift", TierCoreOnly},
	}

	// ---------------------------------------------------------------------------------
	// 1. Unauthenticated Caller Matrix
	// ---------------------------------------------------------------------------------
	t.Run("Unauthenticated callers are rejected with 401 on protected endpoints and allowed on public", func(t *testing.T) {
		for _, ep := range endpoints {
			t.Run(fmt.Sprintf("%s %s", ep.Method, ep.Path), func(t *testing.T) {
				req := httptest.NewRequest(ep.Method, ep.Path, nil)
				rec := httptest.NewRecorder()

				router.ServeHTTP(rec, req)

				if ep.Tier == TierPublic {
					if rec.Code == http.StatusUnauthorized {
						t.Errorf("public endpoint unexpectedly rejected with 401: %s %s", ep.Method, ep.Path)
					}
				} else {
					if rec.Code != http.StatusUnauthorized {
						t.Errorf("protected endpoint failed to reject unauthenticated caller with 401, got %d on %s %s", rec.Code, ep.Method, ep.Path)
					}
				}
			})
		}
	})

	// ---------------------------------------------------------------------------------
	// 2. Hero Caller Matrix
	// ---------------------------------------------------------------------------------
	t.Run("Hero caller is rejected with 403 on Staff, Operational, and Core endpoints", func(t *testing.T) {
		for _, ep := range endpoints {
			if ep.Tier >= TierStaffOnly {
				t.Run(fmt.Sprintf("%s %s", ep.Method, ep.Path), func(t *testing.T) {
					req := httptest.NewRequest(ep.Method, ep.Path, nil)
					req.Header.Set("Authorization", "Bearer "+heroToken)
					rec := httptest.NewRecorder()

					router.ServeHTTP(rec, req)

					if rec.Code != http.StatusForbidden {
						t.Errorf("expected 403 Forbidden for hero on %s %s, got %d. Body: %s", ep.Method, ep.Path, rec.Code, rec.Body.String())
					}
				})
			}
		}
	})

	t.Run("Hero caller passes authorization on HeroOnly endpoints", func(t *testing.T) {
		for _, ep := range endpoints {
			if ep.Tier == TierHeroOnly {
				t.Run(fmt.Sprintf("%s %s", ep.Method, ep.Path), func(t *testing.T) {
					req := httptest.NewRequest(ep.Method, ep.Path, nil)
					req.Header.Set("Authorization", "Bearer "+heroToken)
					rec := httptest.NewRecorder()

					router.ServeHTTP(rec, req)

					if rec.Code == http.StatusForbidden || rec.Code == http.StatusUnauthorized {
						t.Errorf("unexpected auth rejection %d for hero on %s %s. Body: %s", rec.Code, ep.Method, ep.Path, rec.Body.String())
					}
				})
			}
		}
	})

	// ---------------------------------------------------------------------------------
	// 3. Regular Authenticated User Matrix
	// ---------------------------------------------------------------------------------
	t.Run("Regular user is rejected with 403 on HeroOnly, StaffOnly, OperationalOnly, CoreOnly", func(t *testing.T) {
		for _, ep := range endpoints {
			if ep.Tier >= TierHeroOnly {
				t.Run(fmt.Sprintf("%s %s", ep.Method, ep.Path), func(t *testing.T) {
					req := httptest.NewRequest(ep.Method, ep.Path, nil)
					req.Header.Set("Authorization", "Bearer "+regularUserToken)
					rec := httptest.NewRecorder()

					router.ServeHTTP(rec, req)

					if rec.Code != http.StatusForbidden {
						t.Errorf("expected 403 Forbidden for regular user on %s %s, got %d", ep.Method, ep.Path, rec.Code)
					}
				})
			}
		}
	})

	// ---------------------------------------------------------------------------------
	// 4. IT Staff (Non-Operational, Non-Core) Matrix
	// ---------------------------------------------------------------------------------
	t.Run("IT staff is rejected with 403 on Hero, Operational, and Core endpoints", func(t *testing.T) {
		for _, ep := range endpoints {
			if ep.Tier == TierHeroOnly || ep.Tier == TierOperationalOnly || ep.Tier >= TierCoreOnly {
				t.Run(fmt.Sprintf("%s %s", ep.Method, ep.Path), func(t *testing.T) {
					req := httptest.NewRequest(ep.Method, ep.Path, nil)
					req.Header.Set("Authorization", "Bearer "+itStaffToken)
					rec := httptest.NewRecorder()

					router.ServeHTTP(rec, req)

					if rec.Code != http.StatusForbidden {
						t.Errorf("expected 403 Forbidden for IT staff on %s %s, got %d. Body: %s", ep.Method, ep.Path, rec.Code, rec.Body.String())
					}
				})
			}
		}
	})

	t.Run("IT staff passes authorization on Staff endpoints", func(t *testing.T) {
		for _, ep := range endpoints {
			if ep.Tier == TierStaffOnly {
				t.Run(fmt.Sprintf("%s %s", ep.Method, ep.Path), func(t *testing.T) {
					req := httptest.NewRequest(ep.Method, ep.Path, nil)
					req.Header.Set("Authorization", "Bearer "+itStaffToken)
					rec := httptest.NewRecorder()

					router.ServeHTTP(rec, req)

					if rec.Code == http.StatusForbidden || rec.Code == http.StatusUnauthorized {
						t.Errorf("unexpected auth rejection %d for IT staff on %s %s. Body: %s", rec.Code, ep.Method, ep.Path, rec.Body.String())
					}
				})
			}
		}
	})

	// ---------------------------------------------------------------------------------
	// 5. Operational Staff (division_id = 3) Matrix
	// ---------------------------------------------------------------------------------
	t.Run("Operational staff passes authorization on Staff and Operational endpoints", func(t *testing.T) {
		for _, ep := range endpoints {
			if ep.Tier == TierStaffOnly || ep.Tier == TierOperationalOnly {
				t.Run(fmt.Sprintf("%s %s", ep.Method, ep.Path), func(t *testing.T) {
					req := httptest.NewRequest(ep.Method, ep.Path, nil)
					req.Header.Set("Authorization", "Bearer "+opStaffToken)
					rec := httptest.NewRecorder()

					router.ServeHTTP(rec, req)

					if rec.Code == http.StatusForbidden || rec.Code == http.StatusUnauthorized {
						t.Errorf("unexpected auth rejection %d for Operational staff on %s %s. Body: %s", rec.Code, ep.Method, ep.Path, rec.Body.String())
					}
				})
			}
		}
	})

	// ---------------------------------------------------------------------------------
	// 6. Core Staff (role = 'core') Matrix
	// ---------------------------------------------------------------------------------
	t.Run("Core staff passes authorization on Core endpoints", func(t *testing.T) {
		for _, ep := range endpoints {
			if ep.Tier == TierCoreOnly {
				t.Run(fmt.Sprintf("%s %s", ep.Method, ep.Path), func(t *testing.T) {
					req := httptest.NewRequest(ep.Method, ep.Path, nil)
					req.Header.Set("Authorization", "Bearer "+coreStaffToken)
					rec := httptest.NewRecorder()

					router.ServeHTTP(rec, req)

					if rec.Code == http.StatusForbidden || rec.Code == http.StatusUnauthorized {
						t.Errorf("unexpected auth rejection %d for Core staff on %s %s. Body: %s", rec.Code, ep.Method, ep.Path, rec.Body.String())
					}
				})
			}
		}
	})

	// ---------------------------------------------------------------------------------
	// 7. Super Admin Matrix (Universal Staff/Ops/Core Bypass)
	// ---------------------------------------------------------------------------------
	t.Run("Super admin passes authorization on Staff, Operational, and Core endpoints", func(t *testing.T) {
		for _, ep := range endpoints {
			if ep.Tier >= TierStaffOnly {
				t.Run(fmt.Sprintf("%s %s", ep.Method, ep.Path), func(t *testing.T) {
					req := httptest.NewRequest(ep.Method, ep.Path, nil)
					req.Header.Set("Authorization", "Bearer "+superAdminToken)
					rec := httptest.NewRecorder()

					router.ServeHTTP(rec, req)

					if rec.Code == http.StatusForbidden || rec.Code == http.StatusUnauthorized {
						t.Errorf("unexpected auth rejection %d for Super Admin on %s %s. Body: %s", rec.Code, ep.Method, ep.Path, rec.Body.String())
					}
				})
			}
		}
	})
}
