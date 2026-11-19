package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/berbagibitesjogja/core-system/internal/config"
	"github.com/berbagibitesjogja/core-system/internal/response"
	"github.com/google/uuid"
)

func TestDonationLifecycleActions(t *testing.T) {
	pool := getTestPool(t)
	defer pool.Close()

	cfg := config.LoadConfig()
	h := NewDonationHandler(pool, &cfg)

	defer func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM donations WHERE message LIKE 'LifecycleTest %'")
		_, _ = pool.Exec(context.Background(), "DELETE FROM sponsors WHERE name LIKE 'Lifecycle Sponsor %'")
	}()

	sponsorName := fmt.Sprintf("Lifecycle Sponsor %s", uuid.NewString()[:8])
	var sponsorID uuid.UUID
	err := pool.QueryRow(context.Background(), `
		INSERT INTO sponsors (name, variant, address, email, phone, hidden)
		VALUES ($1, 'company', 'Jl. Test KM 1', 'sponsor@lifecycle.com', '62811111111', false)
		RETURNING id
	`, sponsorName).Scan(&sponsorID)
	if err != nil {
		t.Fatalf("failed to insert test sponsor: %v", err)
	}

	var foodItemID int32
	err = pool.QueryRow(context.Background(), "SELECT id FROM food_items LIMIT 1").Scan(&foodItemID)
	if err != nil {
		t.Fatalf("failed to query food item: %v", err)
	}

	var uniCatID uuid.UUID
	err = pool.QueryRow(context.Background(), "SELECT id FROM beneficiary_categories WHERE variant IN ('university', 'kipk') AND deleted_at IS NULL LIMIT 1").Scan(&uniCatID)
	if err != nil {
		t.Fatalf("failed to query university category: %v", err)
	}

	var orgCatID uuid.UUID
	err = pool.QueryRow(context.Background(), "SELECT id FROM beneficiary_categories WHERE variant NOT IN ('university', 'kipk') AND deleted_at IS NULL LIMIT 1").Scan(&orgCatID)
	if err != nil {
		t.Fatalf("failed to query organization category: %v", err)
	}

	createDonation := func(status string, eventAt time.Time, quota, heroQuota, remain int32, withFood bool, catID *uuid.UUID) uuid.UUID {
		var dID uuid.UUID
		err := pool.QueryRow(context.Background(), `
			INSERT INTO donations (sponsor_id, created_by, event_at, quota, hero_quota, remain, address, maps, message, status, hide_from_public, hide_sponsor)
			VALUES ($1, '00000000-0000-0000-0000-000000000001', $2, $3, $4, $5, 'Jl. Test 123', 'https://maps.example.com', 'LifecycleTest ' || gen_random_uuid()::text, $6, false, false)
			RETURNING id
		`, sponsorID, eventAt, quota, heroQuota, remain, status).Scan(&dID)
		if err != nil {
			t.Fatalf("failed to insert test donation: %v", err)
		}

		if withFood {
			_, err = pool.Exec(context.Background(), `
				INSERT INTO foods (donation_id, food_item_id, quantity, unit)
				VALUES ($1, $2, 10.00, 'portion')
			`, dID, foodItemID)
			if err != nil {
				t.Fatalf("failed to insert food: %v", err)
			}
		}

		if catID != nil {
			_, err = pool.Exec(context.Background(), `
				INSERT INTO donation_target (donation_id, beneficiary_category_id)
				VALUES ($1, $2)
			`, dID, *catID)
			if err != nil {
				t.Fatalf("failed to insert target: %v", err)
			}
		}

		return dID
	}

	futureTime := time.Now().Add(24 * time.Hour)
	pastTime := time.Now().Add(-24 * time.Hour)

	t.Run("Invalid donation ID format returns 400", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/donations/not-a-uuid/publish", nil)
		req.SetPathValue("id", "not-a-uuid")
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.PublishDonationHandler(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected 400, got %d", rec.Code)
		}
	})

	t.Run("Non-existent donation ID returns 404", func(t *testing.T) {
		nonExistentID := uuid.NewString()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/donations/"+nonExistentID+"/publish", nil)
		req.SetPathValue("id", nonExistentID)
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.PublishDonationHandler(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("expected 404, got %d", rec.Code)
		}
	})

	t.Run("Publish: Non-draft donation rejected", func(t *testing.T) {
		dID := createDonation("open", futureTime, 20, 10, 10, true, &uniCatID)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/donations/"+dID.String()+"/publish", nil)
		req.SetPathValue("id", dID.String())
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.PublishDonationHandler(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d. Body: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("Publish: Draft with past event_at rejected", func(t *testing.T) {
		dID := createDonation("draft", pastTime, 20, 10, 10, true, &uniCatID)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/donations/"+dID.String()+"/publish", nil)
		req.SetPathValue("id", dID.String())
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.PublishDonationHandler(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d. Body: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("Publish: Draft without foods rejected", func(t *testing.T) {
		dID := createDonation("draft", futureTime, 20, 10, 10, false, &uniCatID)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/donations/"+dID.String()+"/publish", nil)
		req.SetPathValue("id", dID.String())
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.PublishDonationHandler(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d. Body: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("Publish: Draft with organization-only target and hero_quota > 0 rejected", func(t *testing.T) {
		dID := createDonation("draft", futureTime, 20, 10, 10, true, &orgCatID)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/donations/"+dID.String()+"/publish", nil)
		req.SetPathValue("id", dID.String())
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.PublishDonationHandler(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d. Body: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("Publish: Valid draft transitions to open", func(t *testing.T) {
		dID := createDonation("draft", futureTime, 20, 10, 10, true, &uniCatID)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/donations/"+dID.String()+"/publish", nil)
		req.SetPathValue("id", dID.String())
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.PublishDonationHandler(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d. Body: %s", rec.Code, rec.Body.String())
		}

		var dbStatus string
		_ = pool.QueryRow(context.Background(), "SELECT status FROM donations WHERE id = $1", dID).Scan(&dbStatus)
		if dbStatus != "open" {
			t.Errorf("expected db status open, got %s", dbStatus)
		}
	})

	t.Run("Publish: Draft with remain == 0 and hero_quota > 0 transitions to open (no auto-close)", func(t *testing.T) {
		dID := createDonation("draft", futureTime, 20, 10, 0, true, &uniCatID)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/donations/"+dID.String()+"/publish", nil)
		req.SetPathValue("id", dID.String())
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.PublishDonationHandler(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d. Body: %s", rec.Code, rec.Body.String())
		}

		var dbStatus string
		_ = pool.QueryRow(context.Background(), "SELECT status FROM donations WHERE id = $1", dID).Scan(&dbStatus)
		if dbStatus != "open" {
			t.Errorf("expected db status open, got %s", dbStatus)
		}
	})

	t.Run("Close: Non-open donation rejected", func(t *testing.T) {
		dID := createDonation("draft", futureTime, 20, 10, 10, true, &uniCatID)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/donations/"+dID.String()+"/close", nil)
		req.SetPathValue("id", dID.String())
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.CloseDonationHandler(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d. Body: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("Close: Already closed donation rejected", func(t *testing.T) {
		dID := createDonation("closed", futureTime, 20, 10, 0, true, &uniCatID)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/donations/"+dID.String()+"/close", nil)
		req.SetPathValue("id", dID.String())
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.CloseDonationHandler(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d. Body: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("Close: Valid open donation transitions to closed", func(t *testing.T) {
		dID := createDonation("open", futureTime, 20, 10, 10, true, &uniCatID)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/donations/"+dID.String()+"/close", nil)
		req.SetPathValue("id", dID.String())
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.CloseDonationHandler(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d. Body: %s", rec.Code, rec.Body.String())
		}

		var dbStatus string
		_ = pool.QueryRow(context.Background(), "SELECT status FROM donations WHERE id = $1", dID).Scan(&dbStatus)
		if dbStatus != "closed" {
			t.Errorf("expected db status closed, got %s", dbStatus)
		}
	})

	t.Run("Reopen: Non-closed donation rejected", func(t *testing.T) {
		dID := createDonation("open", futureTime, 20, 10, 10, true, &uniCatID)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/donations/"+dID.String()+"/reopen", nil)
		req.SetPathValue("id", dID.String())
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.ReopenDonationHandler(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d. Body: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("Reopen: Closed donation with zero remain rejected", func(t *testing.T) {
		dID := createDonation("closed", futureTime, 20, 10, 0, true, &uniCatID)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/donations/"+dID.String()+"/reopen", nil)
		req.SetPathValue("id", dID.String())
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.ReopenDonationHandler(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d. Body: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("Reopen: Closed donation with past event_at rejected", func(t *testing.T) {
		dID := createDonation("closed", pastTime, 20, 10, 5, true, &uniCatID)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/donations/"+dID.String()+"/reopen", nil)
		req.SetPathValue("id", dID.String())
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.ReopenDonationHandler(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d. Body: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("Reopen: Valid closed donation transitions to open", func(t *testing.T) {
		dID := createDonation("closed", futureTime, 20, 10, 5, true, &uniCatID)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/donations/"+dID.String()+"/reopen", nil)
		req.SetPathValue("id", dID.String())
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.ReopenDonationHandler(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d. Body: %s", rec.Code, rec.Body.String())
		}

		var dbStatus string
		_ = pool.QueryRow(context.Background(), "SELECT status FROM donations WHERE id = $1", dID).Scan(&dbStatus)
		if dbStatus != "open" {
			t.Errorf("expected db status open, got %s", dbStatus)
		}
	})

	t.Run("Complete: Draft or cancelled donation rejected", func(t *testing.T) {
		dID1 := createDonation("draft", futureTime, 20, 10, 10, true, &uniCatID)
		req1 := httptest.NewRequest(http.MethodPost, "/api/v1/donations/"+dID1.String()+"/complete", nil)
		req1.SetPathValue("id", dID1.String())
		req1 = setStaffAuth(req1)
		rec1 := httptest.NewRecorder()
		h.CompleteDonationHandler(rec1, req1)
		if rec1.Code != http.StatusBadRequest {
			t.Errorf("expected 400 for draft, got %d", rec1.Code)
		}

		dID2 := createDonation("cancelled", futureTime, 20, 10, 10, true, &uniCatID)
		req2 := httptest.NewRequest(http.MethodPost, "/api/v1/donations/"+dID2.String()+"/complete", nil)
		req2.SetPathValue("id", dID2.String())
		req2 = setStaffAuth(req2)
		rec2 := httptest.NewRecorder()
		h.CompleteDonationHandler(rec2, req2)
		if rec2.Code != http.StatusBadRequest {
			t.Errorf("expected 400 for cancelled, got %d", rec2.Code)
		}
	})

	t.Run("Complete: Already completed donation rejected", func(t *testing.T) {
		dID := createDonation("completed", pastTime, 20, 10, 0, true, &uniCatID)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/donations/"+dID.String()+"/complete", nil)
		req.SetPathValue("id", dID.String())
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.CompleteDonationHandler(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d. Body: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("Complete: Valid open and closed donations transition to completed", func(t *testing.T) {
		dIDOpen := createDonation("open", futureTime, 20, 10, 5, true, &uniCatID)
		reqOpen := httptest.NewRequest(http.MethodPost, "/api/v1/donations/"+dIDOpen.String()+"/complete", nil)
		reqOpen.SetPathValue("id", dIDOpen.String())
		reqOpen = setStaffAuth(reqOpen)
		recOpen := httptest.NewRecorder()
		h.CompleteDonationHandler(recOpen, reqOpen)
		if recOpen.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for open, got %d. Body: %s", recOpen.Code, recOpen.Body.String())
		}

		dIDClosed := createDonation("closed", futureTime, 20, 10, 0, true, &uniCatID)
		reqClosed := httptest.NewRequest(http.MethodPost, "/api/v1/donations/"+dIDClosed.String()+"/complete", nil)
		reqClosed.SetPathValue("id", dIDClosed.String())
		reqClosed = setStaffAuth(reqClosed)
		recClosed := httptest.NewRecorder()
		h.CompleteDonationHandler(recClosed, reqClosed)
		if recClosed.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for closed, got %d. Body: %s", recClosed.Code, recClosed.Body.String())
		}
	})

	t.Run("Cancel: Completed donation cannot be cancelled", func(t *testing.T) {
		dID := createDonation("completed", pastTime, 20, 10, 0, true, &uniCatID)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/donations/"+dID.String()+"/cancel", nil)
		req.SetPathValue("id", dID.String())
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.CancelDonationHandler(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d. Body: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("Cancel: Already cancelled donation rejected", func(t *testing.T) {
		dID := createDonation("cancelled", futureTime, 20, 10, 10, true, &uniCatID)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/donations/"+dID.String()+"/cancel", nil)
		req.SetPathValue("id", dID.String())
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.CancelDonationHandler(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d. Body: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("Cancel: Draft, open, and closed donations transition to cancelled", func(t *testing.T) {
		for _, status := range []string{"draft", "open", "closed"} {
			dID := createDonation(status, futureTime, 20, 10, 5, true, &uniCatID)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/donations/"+dID.String()+"/cancel", nil)
			req.SetPathValue("id", dID.String())
			req = setStaffAuth(req)
			rec := httptest.NewRecorder()

			h.CancelDonationHandler(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200 OK for %s, got %d. Body: %s", status, rec.Code, rec.Body.String())
			}

			var dbStatus string
			_ = pool.QueryRow(context.Background(), "SELECT status FROM donations WHERE id = $1", dID).Scan(&dbStatus)
			if dbStatus != "cancelled" {
				t.Errorf("expected db status cancelled for %s, got %s", status, dbStatus)
			}
		}
	})
}

func TestPhase2CorrectnessAndDomainStateMachine(t *testing.T) {
	pool := getTestPool(t)
	defer pool.Close()

	cfg := config.LoadConfig()
	h := NewDonationHandler(pool, &cfg)

	defer func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM donations WHERE message LIKE 'Phase2Test%'")
		_, _ = pool.Exec(context.Background(), "DELETE FROM sponsors WHERE name LIKE 'Phase2 Sponsor%'")
		_, _ = pool.Exec(context.Background(), "DELETE FROM beneficiary_categories WHERE name LIKE 'Phase2 Cat%'")
		_, _ = pool.Exec(context.Background(), "DELETE FROM food_items WHERE name LIKE 'Phase2 Food%'")
	}()

	foodName := "Phase2 Food " + uuid.NewString()[:8]
	var foodItemID int32
	err := pool.QueryRow(context.Background(), "INSERT INTO food_items (name) VALUES ($1) RETURNING id", foodName).Scan(&foodItemID)
	if err != nil {
		t.Fatalf("failed to insert food item: %v", err)
	}

	sponsorName := "Phase2 Sponsor " + uuid.NewString()[:8]
	var sponsorID uuid.UUID
	err = pool.QueryRow(context.Background(),
		"INSERT INTO sponsors (name, variant, hidden, hide_donations) VALUES ($1, 'company', false, false) RETURNING id",
		sponsorName,
	).Scan(&sponsorID)
	if err != nil {
		t.Fatalf("failed to insert sponsor: %v", err)
	}

	var unhiddenCatID, hiddenCatID1, hiddenCatID2, orgCatID uuid.UUID
	err = pool.QueryRow(context.Background(), "INSERT INTO beneficiary_categories (name, variant, hidden) VALUES ($1, 'university', false) RETURNING id", "Phase2 Cat Uni "+uuid.NewString()[:8]).Scan(&unhiddenCatID)
	if err != nil {
		t.Fatalf("failed to insert unhidden cat: %v", err)
	}
	err = pool.QueryRow(context.Background(), "INSERT INTO beneficiary_categories (name, variant, hidden) VALUES ($1, 'orphanage', true) RETURNING id", "Phase2 Cat Hidden 1 "+uuid.NewString()[:8]).Scan(&hiddenCatID1)
	if err != nil {
		t.Fatalf("failed to insert hidden cat 1: %v", err)
	}
	err = pool.QueryRow(context.Background(), "INSERT INTO beneficiary_categories (name, variant, hidden) VALUES ($1, 'nursing_home', true) RETURNING id", "Phase2 Cat Hidden 2 "+uuid.NewString()[:8]).Scan(&hiddenCatID2)
	if err != nil {
		t.Fatalf("failed to insert hidden cat 2: %v", err)
	}
	err = pool.QueryRow(context.Background(), "INSERT INTO beneficiary_categories (name, variant, hidden) VALUES ($1, 'shelter', false) RETURNING id", "Phase2 Cat Org "+uuid.NewString()[:8]).Scan(&orgCatID)
	if err != nil {
		t.Fatalf("failed to insert org cat: %v", err)
	}

	t.Run("B1 Fix: Org-only open donation remains open on unrelated PATCH", func(t *testing.T) {
		var dID uuid.UUID
		err := pool.QueryRow(context.Background(),
			"INSERT INTO donations (sponsor_id, created_by, event_at, quota, hero_quota, remain, message, status, hide_from_public) VALUES ($1, '00000000-0000-0000-0000-000000000001', NOW() + INTERVAL '24 hours', 50, 0, 0, 'Phase2Test Org-Only Open', 'open', false) RETURNING id",
			sponsorID,
		).Scan(&dID)
		if err != nil {
			t.Fatalf("failed to insert donation: %v", err)
		}
		_, _ = pool.Exec(context.Background(), "INSERT INTO foods (donation_id, food_item_id, quantity, unit) VALUES ($1, $2, 10, 'portion')", dID, foodItemID)
		_, _ = pool.Exec(context.Background(), "INSERT INTO donation_target (donation_id, beneficiary_category_id) VALUES ($1, $2)", dID, orgCatID)

		req := httptest.NewRequest(http.MethodPatch, "/api/v1/donations/"+dID.String(), strings.NewReader(`{"message": "Phase2Test Updated Note"}`))
		req.SetPathValue("id", dID.String())
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.UpdateDonationHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d. Body: %s", rec.Code, rec.Body.String())
		}
		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		dataBytes, _ := json.Marshal(resp.Data)
		var staffResp DonationStaffResponse
		_ = json.Unmarshal(dataBytes, &staffResp)

		if staffResp.Status != "open" {
			t.Errorf("B1 regression! Org-only donation flipped from open to '%s' on unrelated message edit", staffResp.Status)
		}
	})

	t.Run("B1 Fix: Manually closed donation with spots remaining stays closed on message edit", func(t *testing.T) {
		var dID uuid.UUID
		err := pool.QueryRow(context.Background(),
			"INSERT INTO donations (sponsor_id, created_by, event_at, quota, hero_quota, remain, message, status, hide_from_public) VALUES ($1, '00000000-0000-0000-0000-000000000001', NOW() + INTERVAL '24 hours', 50, 20, 10, 'Phase2Test Manually Closed', 'closed', false) RETURNING id",
			sponsorID,
		).Scan(&dID)
		if err != nil {
			t.Fatalf("failed to insert donation: %v", err)
		}

		req := httptest.NewRequest(http.MethodPatch, "/api/v1/donations/"+dID.String(), strings.NewReader(`{"message": "Phase2Test Closed Note Update"}`))
		req.SetPathValue("id", dID.String())
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.UpdateDonationHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d", rec.Code)
		}
		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		dataBytes, _ := json.Marshal(resp.Data)
		var staffResp DonationStaffResponse
		_ = json.Unmarshal(dataBytes, &staffResp)

		if staffResp.Status != "closed" {
			t.Errorf("expected status to stay 'closed', got '%s'", staffResp.Status)
		}
	})

	t.Run("B1 Fix: Auto-reopen does not reopen event with past event_at", func(t *testing.T) {
		var dID uuid.UUID
		err := pool.QueryRow(context.Background(),
			"INSERT INTO donations (sponsor_id, created_by, event_at, quota, hero_quota, remain, message, status, hide_from_public) VALUES ($1, '00000000-0000-0000-0000-000000000001', NOW() - INTERVAL '2 hours', 50, 10, 0, 'Phase2Test Past Closed', 'closed', false) RETURNING id",
			sponsorID,
		).Scan(&dID)
		if err != nil {
			t.Fatalf("failed to insert donation: %v", err)
		}

		req := httptest.NewRequest(http.MethodPatch, "/api/v1/donations/"+dID.String(), strings.NewReader(`{"hero_quota": 15}`))
		req.SetPathValue("id", dID.String())
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.UpdateDonationHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d. Body: %s", rec.Code, rec.Body.String())
		}
		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		dataBytes, _ := json.Marshal(resp.Data)
		var staffResp DonationStaffResponse
		_ = json.Unmarshal(dataBytes, &staffResp)

		if staffResp.Status != "closed" {
			t.Errorf("expected past event to remain 'closed' despite quota increase, got '%s'", staffResp.Status)
		}
		if staffResp.Remain != 15 {
			t.Errorf("expected remain = 15, got %d", staffResp.Remain)
		}
	})

	t.Run("B2 Fix: is_full strictly requires hero_quota > 0 && remain == 0", func(t *testing.T) {
		var orgID uuid.UUID
		err := pool.QueryRow(context.Background(),
			"INSERT INTO donations (sponsor_id, created_by, event_at, quota, hero_quota, remain, message, status, hide_from_public) VALUES ($1, '00000000-0000-0000-0000-000000000001', NOW() + INTERVAL '24 hours', 50, 0, 0, 'Phase2Test Org-Only IsFull', 'open', false) RETURNING id",
			sponsorID,
		).Scan(&orgID)
		if err != nil {
			t.Fatalf("failed to insert org-only donation: %v", err)
		}

		pubReq := httptest.NewRequest(http.MethodGet, "/api/v1/donations/"+orgID.String(), nil)
		pubReq.SetPathValue("id", orgID.String())
		pubRec := httptest.NewRecorder()
		h.GetDonationByIDHandler(pubRec, pubReq)
		if pubRec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d", pubRec.Code)
		}
		var pubResp1 response.Response
		_ = json.Unmarshal(pubRec.Body.Bytes(), &pubResp1)
		dataBytes1, _ := json.Marshal(pubResp1.Data)
		var pubDonation1 DonationPublicResponse
		_ = json.Unmarshal(dataBytes1, &pubDonation1)

		if pubDonation1.IsFull {
			t.Errorf("B2 regression! Org-only donation (hero_quota: 0) had is_full: true")
		}

		var fullID uuid.UUID
		err = pool.QueryRow(context.Background(),
			"INSERT INTO donations (sponsor_id, created_by, event_at, quota, hero_quota, remain, message, status, hide_from_public) VALUES ($1, '00000000-0000-0000-0000-000000000001', NOW() + INTERVAL '24 hours', 50, 10, 0, 'Phase2Test Full Hero', 'closed', false) RETURNING id",
			sponsorID,
		).Scan(&fullID)
		if err != nil {
			t.Fatalf("failed to insert full donation: %v", err)
		}

		pubReq2 := httptest.NewRequest(http.MethodGet, "/api/v1/donations/"+fullID.String(), nil)
		pubReq2.SetPathValue("id", fullID.String())
		pubRec2 := httptest.NewRecorder()
		h.GetDonationByIDHandler(pubRec2, pubReq2)
		if pubRec2.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d", pubRec2.Code)
		}
		var pubResp2 response.Response
		_ = json.Unmarshal(pubRec2.Body.Bytes(), &pubResp2)
		dataBytes2, _ := json.Marshal(pubResp2.Data)
		var pubDonation2 DonationPublicResponse
		_ = json.Unmarshal(dataBytes2, &pubDonation2)

		if !pubDonation2.IsFull {
			t.Errorf("expected is_full: true for filled hero quota, got false")
		}

		var closedWithSpotsID uuid.UUID
		err = pool.QueryRow(context.Background(),
			"INSERT INTO donations (sponsor_id, created_by, event_at, quota, hero_quota, remain, message, status, hide_from_public) VALUES ($1, '00000000-0000-0000-0000-000000000001', NOW() + INTERVAL '24 hours', 50, 10, 5, 'Phase2Test Closed With Spots', 'closed', false) RETURNING id",
			sponsorID,
		).Scan(&closedWithSpotsID)
		if err != nil {
			t.Fatalf("failed to insert closed donation with spots: %v", err)
		}

		pubReq3 := httptest.NewRequest(http.MethodGet, "/api/v1/donations/"+closedWithSpotsID.String(), nil)
		pubReq3.SetPathValue("id", closedWithSpotsID.String())
		pubRec3 := httptest.NewRecorder()
		h.GetDonationByIDHandler(pubRec3, pubReq3)
		if pubRec3.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d", pubRec3.Code)
		}
		var pubResp3 response.Response
		_ = json.Unmarshal(pubRec3.Body.Bytes(), &pubResp3)
		dataBytes3, _ := json.Marshal(pubResp3.Data)
		var pubDonation3 DonationPublicResponse
		_ = json.Unmarshal(dataBytes3, &pubDonation3)

		if pubDonation3.IsFull {
			t.Errorf("B2 regression! Manually closed donation with remain=5 had is_full: true")
		}
	})

	t.Run("B3 / D1: Optional targets on create and update", func(t *testing.T) {
		body := fmt.Sprintf(`{
			"sponsor_id": "%s",
			"event_at": "%s",
			"quota": 30,
			"hero_quota": 20,
			"foods": [{"food_item_id": %d, "quantity": 10, "unit": "portion"}],
			"beneficiary_category_ids": []
		}`, sponsorID.String(), time.Now().Add(24*time.Hour).Format(time.RFC3339), foodItemID)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/donations", strings.NewReader(body))
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.CreateDonationHandler(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201 Created with empty targets, got %d. Body: %s", rec.Code, rec.Body.String())
		}
		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		dataBytes, _ := json.Marshal(resp.Data)
		var created DonationStaffResponse
		_ = json.Unmarshal(dataBytes, &created)

		if len(created.Targets) != 0 {
			t.Errorf("expected 0 targets on created general food drive, got %d", len(created.Targets))
		}

		body2 := fmt.Sprintf(`{"beneficiary_category_ids": ["%s"], "hero_quota": 0}`, orgCatID.String())
		req2 := httptest.NewRequest(http.MethodPatch, "/api/v1/donations/"+created.ID, strings.NewReader(body2))
		req2.SetPathValue("id", created.ID)
		req2 = setStaffAuth(req2)
		rec2 := httptest.NewRecorder()

		h.UpdateDonationHandler(rec2, req2)
		if rec2.Code != http.StatusOK {
			t.Fatalf("expected 200 OK adding target, got %d. Body: %s", rec2.Code, rec2.Body.String())
		}

		body3 := `{"beneficiary_category_ids": []}`
		req3 := httptest.NewRequest(http.MethodPatch, "/api/v1/donations/"+created.ID, strings.NewReader(body3))
		req3.SetPathValue("id", created.ID)
		req3 = setStaffAuth(req3)
		rec3 := httptest.NewRecorder()

		h.UpdateDonationHandler(rec3, req3)
		if rec3.Code != http.StatusOK {
			t.Fatalf("expected 200 OK clearing targets with empty slice, got %d. Body: %s", rec3.Code, rec3.Body.String())
		}
		var resp3 response.Response
		_ = json.Unmarshal(rec3.Body.Bytes(), &resp3)
		dataBytes3, _ := json.Marshal(resp3.Data)
		var cleared DonationStaffResponse
		_ = json.Unmarshal(dataBytes3, &cleared)

		if len(cleared.Targets) != 0 {
			t.Errorf("expected targets to be cleared to 0 items, got %d", len(cleared.Targets))
		}
	})

	t.Run("B3 / Peer Review 4: Multiple hidden categories collapsed into single Hidden institution item", func(t *testing.T) {
		var multiCatID uuid.UUID
		err := pool.QueryRow(context.Background(),
			"INSERT INTO donations (sponsor_id, created_by, event_at, quota, hero_quota, remain, message, status, hide_from_public) VALUES ($1, '00000000-0000-0000-0000-000000000001', NOW() + INTERVAL '24 hours', 50, 10, 10, 'Phase2Test Multi-Cat Hidden Collapse', 'open', false) RETURNING id",
			sponsorID,
		).Scan(&multiCatID)
		if err != nil {
			t.Fatalf("failed to insert multi-cat donation: %v", err)
		}
		_, _ = pool.Exec(context.Background(), "INSERT INTO foods (donation_id, food_item_id, quantity, unit) VALUES ($1, $2, 10, 'portion')", multiCatID, foodItemID)
		_, _ = pool.Exec(context.Background(), "INSERT INTO donation_target (donation_id, beneficiary_category_id) VALUES ($1, $2), ($1, $3), ($1, $4)", multiCatID, unhiddenCatID, hiddenCatID1, hiddenCatID2)

		staffReq := httptest.NewRequest(http.MethodGet, "/api/v1/donations/"+multiCatID.String(), nil)
		staffReq.SetPathValue("id", multiCatID.String())
		staffReq = setStaffAuth(staffReq)
		staffRec := httptest.NewRecorder()
		h.GetDonationByIDHandler(staffRec, staffReq)
		if staffRec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for staff, got %d", staffRec.Code)
		}
		var staffResp response.Response
		_ = json.Unmarshal(staffRec.Body.Bytes(), &staffResp)
		staffData, _ := json.Marshal(staffResp.Data)
		var staffDonation DonationStaffResponse
		_ = json.Unmarshal(staffData, &staffDonation)
		if len(staffDonation.Targets) != 3 {
			t.Fatalf("expected staff to view all 3 targets, got %d", len(staffDonation.Targets))
		}

		pubReq := httptest.NewRequest(http.MethodGet, "/api/v1/donations/"+multiCatID.String(), nil)
		pubReq.SetPathValue("id", multiCatID.String())
		pubRec := httptest.NewRecorder()
		h.GetDonationByIDHandler(pubRec, pubReq)
		if pubRec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for public, got %d", pubRec.Code)
		}
		var pubResp response.Response
		_ = json.Unmarshal(pubRec.Body.Bytes(), &pubResp)
		pubData, _ := json.Marshal(pubResp.Data)
		var pubDonation DonationPublicResponse
		_ = json.Unmarshal(pubData, &pubDonation)

		if len(pubDonation.Targets) != 2 {
			t.Fatalf("expected public to view exactly 2 targets (1 unhidden + 1 collapsed Hidden institution), got %d: %+v", len(pubDonation.Targets), pubDonation.Targets)
		}

		if pubDonation.Targets[0].BeneficiaryCategoryID == nil || *pubDonation.Targets[0].BeneficiaryCategoryID != unhiddenCatID.String() {
			t.Errorf("expected first target to be unhidden category ID %s, got %v", unhiddenCatID.String(), pubDonation.Targets[0].BeneficiaryCategoryID)
		}
		if pubDonation.Targets[1].BeneficiaryCategoryID != nil {
			t.Errorf("expected collapsed hidden target to have null beneficiary_category_id, got %v", *pubDonation.Targets[1].BeneficiaryCategoryID)
		}
		if pubDonation.Targets[1].Name != "Hidden institution" {
			t.Errorf("expected collapsed hidden target name 'Hidden institution', got '%s'", pubDonation.Targets[1].Name)
		}
		if pubDonation.Targets[1].Variant != nil {
			t.Errorf("expected collapsed hidden target to have null variant, got %v", *pubDonation.Targets[1].Variant)
		}

		listReq := httptest.NewRequest(http.MethodGet, "/api/v1/donations", nil)
		listRec := httptest.NewRecorder()
		h.ListDonationsHandler(listRec, listReq)
		if listRec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for public list, got %d", listRec.Code)
		}
		var listResp response.Response
		_ = json.Unmarshal(listRec.Body.Bytes(), &listResp)
		listData, _ := json.Marshal(listResp.Data)
		var listItems []DonationPublicResponse
		_ = json.Unmarshal(listData, &listItems)

		found := false
		for _, item := range listItems {
			if item.ID == multiCatID.String() {
				found = true
				if len(item.Targets) != 2 {
					t.Fatalf("expected 2 targets in public list for multi-cat donation, got %d: %+v", len(item.Targets), item.Targets)
				}
				if item.Targets[1].BeneficiaryCategoryID != nil || item.Targets[1].Name != "Hidden institution" {
					t.Errorf("expected collapsed 'Hidden institution' in public list, got %+v", item.Targets[1])
				}
			}
		}
		if !found {
			t.Errorf("multi-cat donation %s not found in public list", multiCatID.String())
		}
	})
}

func TestDonationDefensiveHygiene(t *testing.T) {
	pool := getTestPool(t)
	defer pool.Close()

	cfg := config.LoadConfig()
	h := NewDonationHandler(pool, &cfg)
	ctx := context.Background()

	// 1. Reject draft publication if sponsor is soft-deleted
	t.Run("Reject publishing draft if sponsor has been soft-deleted", func(t *testing.T) {
		var sponsorID uuid.UUID
		err := pool.QueryRow(ctx, `
			INSERT INTO sponsors (name, email, phone, variant)
			VALUES ('Publish Deleted Sponsor', 'pubdel@example.com', '081234567891', 'individual')
			RETURNING id;
		`).Scan(&sponsorID)
		if err != nil {
			t.Fatalf("failed to insert sponsor: %v", err)
		}
		defer func() {
			_, _ = pool.Exec(ctx, "DELETE FROM donations WHERE sponsor_id = $1", sponsorID)
			_, _ = pool.Exec(ctx, "DELETE FROM sponsors WHERE id = $1", sponsorID)
		}()

		// Create draft donation
		var donationID uuid.UUID
		futureTime := time.Now().Add(48 * time.Hour)
		err = pool.QueryRow(ctx, `
			INSERT INTO donations (
				sponsor_id, event_at, quota, hero_quota, remain,
				address, message, status, hide_from_public, hide_sponsor
			) VALUES (
				$1, $2, 100, 50, 50,
				'Draft Address', 'Draft Message', 'draft', FALSE, FALSE
			) RETURNING id;
		`, sponsorID, futureTime).Scan(&donationID)
		if err != nil {
			t.Fatalf("failed to create draft donation: %v", err)
		}

		var foodItemID int32
		err = pool.QueryRow(ctx, "SELECT id FROM food_items LIMIT 1").Scan(&foodItemID)
		if err != nil {
			err = pool.QueryRow(ctx, "INSERT INTO food_items (name) VALUES ('Test Food Item') RETURNING id").Scan(&foodItemID)
			if err != nil {
				t.Fatalf("failed to get/insert food item: %v", err)
			}
		}

		// Add required food item so only sponsor check blocks publication
		_, err = pool.Exec(ctx, `
			INSERT INTO foods (donation_id, food_item_id, quantity, unit)
			VALUES ($1, $2, 10.0, 'portion');
		`, donationID, foodItemID)
		if err != nil {
			t.Fatalf("failed to insert food item: %v", err)
		}

		// Soft-delete the sponsor
		_, err = pool.Exec(ctx, `UPDATE sponsors SET deleted_at = NOW() WHERE id = $1`, sponsorID)
		if err != nil {
			t.Fatalf("failed to soft delete sponsor: %v", err)
		}

		// Try to publish
		req := httptest.NewRequest(http.MethodPost, "/api/v1/donations/"+donationID.String()+"/publish", nil)
		req.SetPathValue("id", donationID.String())
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.PublishDonationHandler(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 Bad Request, got %d: %s", rec.Code, rec.Body.String())
		}

		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp["code"] != "VAL_002" {
			t.Errorf("expected error code VAL_002, got %v", resp["code"])
		}
		if resp["message"] != "Sponsor has been deleted" {
			t.Errorf("expected message 'Sponsor has been deleted', got %v", resp["message"])
		}
	})

	// 2. Reject past event_at on open donation
	t.Run("Reject updating event_at to the past on an open donation", func(t *testing.T) {
		var sponsorID uuid.UUID
		err := pool.QueryRow(ctx, `
			INSERT INTO sponsors (name, email, phone, variant)
			VALUES ('Past Event Sponsor', 'pastevent@example.com', '081234567892', 'individual')
			RETURNING id;
		`).Scan(&sponsorID)
		if err != nil {
			t.Fatalf("failed to insert sponsor: %v", err)
		}
		defer func() {
			_, _ = pool.Exec(ctx, "DELETE FROM donations WHERE sponsor_id = $1", sponsorID)
			_, _ = pool.Exec(ctx, "DELETE FROM sponsors WHERE id = $1", sponsorID)
		}()

		var donationID uuid.UUID
		futureTime := time.Now().Add(24 * time.Hour)
		err = pool.QueryRow(ctx, `
			INSERT INTO donations (
				sponsor_id, event_at, quota, hero_quota, remain,
				address, message, status, hide_from_public, hide_sponsor
			) VALUES (
				$1, $2, 50, 20, 20,
				'Active Address', 'Active Message', 'open', FALSE, FALSE
			) RETURNING id;
		`, sponsorID, futureTime).Scan(&donationID)
		if err != nil {
			t.Fatalf("failed to create open donation: %v", err)
		}

		// Try to update event_at to past
		pastTimeStr := time.Now().Add(-2 * time.Hour).Format(time.RFC3339)
		patchBody := map[string]any{
			"event_at": pastTimeStr,
		}
		bodyBytes, _ := json.Marshal(patchBody)
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/donations/"+donationID.String(), bytes.NewReader(bodyBytes))
		req.SetPathValue("id", donationID.String())
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.UpdateDonationHandler(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 Bad Request, got %d", rec.Code)
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		errs, ok := resp["errors"].(map[string]any)
		if !ok || errs["event_at"] != "Distribution event cannot be in the past for an open donation" {
			t.Errorf("expected error 'Distribution event cannot be in the past for an open donation', got: %+v", resp)
		}

		// Update to future time succeeds
		newFutureStr := time.Now().Add(72 * time.Hour).Format(time.RFC3339)
		validBody := map[string]any{
			"event_at": newFutureStr,
		}
		validBytes, _ := json.Marshal(validBody)
		req2 := httptest.NewRequest(http.MethodPatch, "/api/v1/donations/"+donationID.String(), bytes.NewReader(validBytes))
		req2.SetPathValue("id", donationID.String())
		req2 = setStaffAuth(req2)
		rec2 := httptest.NewRecorder()

		h.UpdateDonationHandler(rec2, req2)
		if rec2.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d: %s", rec2.Code, rec2.Body.String())
		}
	})

	// 3. Search wildcard escaping in donations staff list
	t.Run("Literal % and _ in donation staff search are escaped", func(t *testing.T) {
		var sponsorID uuid.UUID
		err := pool.QueryRow(ctx, `
			INSERT INTO sponsors (name, email, phone, variant)
			VALUES ('Wildcard Donation Sponsor', 'wildcard_don@example.com', '081234567893', 'company')
			RETURNING id;
		`).Scan(&sponsorID)
		if err != nil {
			t.Fatalf("failed to insert sponsor: %v", err)
		}
		defer func() {
			_, _ = pool.Exec(ctx, "DELETE FROM donations WHERE sponsor_id = $1", sponsorID)
			_, _ = pool.Exec(ctx, "DELETE FROM sponsors WHERE id = $1", sponsorID)
		}()

		future := time.Now().Add(24 * time.Hour)
		_, err = pool.Exec(ctx, `
			INSERT INTO donations (sponsor_id, event_at, quota, hero_quota, remain, address, status, hide_from_public, hide_sponsor)
			VALUES
				($1, $2, 10, 5, 5, 'Jalan Solo % KM 5', 'open', FALSE, FALSE),
				($1, $2, 10, 5, 5, 'Jalan Solo 100 KM 5', 'open', FALSE, FALSE),
				($1, $2, 10, 5, 5, 'Jalan Kaliurang a_b', 'open', FALSE, FALSE),
				($1, $2, 10, 5, 5, 'Jalan Kaliurang axb', 'open', FALSE, FALSE);
		`, sponsorID, future)
		if err != nil {
			t.Fatalf("failed to insert wildcard test donations: %v", err)
		}

		// Search literal %
		searchURL := "/api/v1/donations?search=" + url.QueryEscape("Solo %")
		req := httptest.NewRequest(http.MethodGet, searchURL, nil)
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()
		h.ListDonationsHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d", rec.Code)
		}
		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		dataBytes, _ := json.Marshal(resp.Data)
		var list []DonationStaffResponse
		_ = json.Unmarshal(dataBytes, &list)

		if len(list) != 1 || *list[0].Address != "Jalan Solo % KM 5" {
			t.Errorf("expected 1 donation matching literal %%, got %d", len(list))
		}

		// Search literal _
		searchURL2 := "/api/v1/donations?search=" + url.QueryEscape("Kaliurang a_b")
		req2 := httptest.NewRequest(http.MethodGet, searchURL2, nil)
		req2 = setStaffAuth(req2)
		rec2 := httptest.NewRecorder()
		h.ListDonationsHandler(rec2, req2)

		if rec2.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d", rec2.Code)
		}
		var resp2 response.Response
		_ = json.Unmarshal(rec2.Body.Bytes(), &resp2)
		dataBytes2, _ := json.Marshal(resp2.Data)
		var list2 []DonationStaffResponse
		_ = json.Unmarshal(dataBytes2, &list2)

		if len(list2) != 1 || *list2[0].Address != "Jalan Kaliurang a_b" {
			t.Errorf("expected 1 donation matching literal _, got %d", len(list2))
		}
	})
}
