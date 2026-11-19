package handler

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/berbagibitesjogja/core-system/internal/auth"
	"github.com/berbagibitesjogja/core-system/internal/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// withStaffClaims attaches staff claims into the HTTP request context.
func withStaffClaims(r *http.Request, userID uuid.UUID, role string, divisionID int32) *http.Request {
	claims := &auth.Claims{
		UserID:     userID,
		Role:       role,
		DivisionID: divisionID,
		IsStaff:    true,
		Email:      role + "@berbagibitesjogja.com",
	}
	ctx := middleware.WithClaims(r.Context(), claims)
	return r.WithContext(ctx)
}

// withHeroClaims attaches hero claims into the HTTP request context.
func withHeroClaims(r *http.Request, userID uuid.UUID) *http.Request {
	claims := &auth.Claims{
		UserID:  userID,
		IsHero:  true,
		IsStaff: false,
		Email:   "hero@example.com",
	}
	ctx := middleware.WithClaims(r.Context(), claims)
	return r.WithContext(ctx)
}

// createTestSponsorFixture creates an active test sponsor row and registers cleanup.
func createTestSponsorFixture(t *testing.T, pool *pgxpool.Pool, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	ctx := context.Background()
	err := pool.QueryRow(ctx, `
		INSERT INTO sponsors (name, email)
		VALUES ($1, 'sponsor_' || gen_random_uuid() || '@test.com')
		RETURNING id
	`, name).Scan(&id)
	if err != nil {
		t.Fatalf("failed to create sponsor fixture: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DELETE FROM sponsors WHERE id = $1", id)
	})
	return id
}

// createTestFoodItemFixture creates a test food item row and registers cleanup.
func createTestFoodItemFixture(t *testing.T, pool *pgxpool.Pool, name string) int {
	t.Helper()
	var id int
	ctx := context.Background()
	err := pool.QueryRow(ctx, `
		INSERT INTO food_items (name)
		VALUES ($1 || ' ' || gen_random_uuid())
		RETURNING id
	`, name).Scan(&id)
	if err != nil {
		t.Fatalf("failed to create food item fixture: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DELETE FROM food_items WHERE id = $1", id)
	})
	return id
}

// createTestDonationFixture creates an active test donation row and registers cleanup.
func createTestDonationFixture(t *testing.T, pool *pgxpool.Pool, sponsorID uuid.UUID, status string, quota int) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	ctx := context.Background()
	eventAt := time.Now().Add(24 * time.Hour)
	if status == "completed" {
		eventAt = time.Now().Add(-24 * time.Hour)
	}
	err := pool.QueryRow(ctx, `
		INSERT INTO donations (sponsor_id, event_at, quota, hero_quota, remain, status, hide_from_public)
		VALUES ($1, $2, $3, $3, $3, $4, false)
		RETURNING id
	`, sponsorID, eventAt, quota, status).Scan(&id)
	if err != nil {
		t.Fatalf("failed to create donation fixture: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DELETE FROM foods WHERE donation_id = $1", id)
		_, _ = pool.Exec(ctx, "DELETE FROM donations WHERE id = $1", id)
	})
	return id
}
