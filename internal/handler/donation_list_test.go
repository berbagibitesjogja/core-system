package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/berbagibitesjogja/core-system/internal/config"
	"github.com/berbagibitesjogja/core-system/internal/response"
	"github.com/google/uuid"
)

func TestListDonationsHandler(t *testing.T) {
	pool := getTestPool(t)
	defer pool.Close()

	cfg := config.LoadConfig()
	h := NewDonationHandler(pool, &cfg)

	// Clean up any test records created
	defer func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM donations WHERE message LIKE 'ListTest %'")
		_, _ = pool.Exec(context.Background(), "DELETE FROM sponsors WHERE name LIKE 'ListTest Sponsor %'")
		_, _ = pool.Exec(context.Background(), "DELETE FROM beneficiary_categories WHERE name LIKE 'ListTest Cat %'")
	}()

	// 1. Create test sponsors: unhidden and hidden
	var unhiddenSponsorID, hiddenSponsorID uuid.UUID
	err := pool.QueryRow(context.Background(), `
		INSERT INTO sponsors (name, variant, address, email, phone, hidden, hide_donations)
		VALUES ('ListTest Sponsor Unhidden', 'company', 'Jl. Kaliurang KM 7', 'unhidden@listtest.com', '62811112222', false, false)
		RETURNING id
	`).Scan(&unhiddenSponsorID)
	if err != nil {
		t.Fatalf("failed to insert unhidden sponsor: %v", err)
	}

	err = pool.QueryRow(context.Background(), `
		INSERT INTO sponsors (name, variant, address, email, phone, hidden)
		VALUES ('ListTest Sponsor Hidden', 'company', 'Jl. Gejayan No. 45', 'hidden@listtest.com', '62833334444', true)
		RETURNING id
	`).Scan(&hiddenSponsorID)
	if err != nil {
		t.Fatalf("failed to insert hidden sponsor: %v", err)
	}

	// 2. Fetch a food item from seeders
	var foodItemID int32
	err = pool.QueryRow(context.Background(), "SELECT id FROM food_items LIMIT 1").Scan(&foodItemID)
	if err != nil {
		t.Fatalf("failed to query food item from seeders: %v", err)
	}

	// 3. Create test categories: unhidden and hidden
	var unhiddenCatID, hiddenCatID uuid.UUID
	err = pool.QueryRow(context.Background(), `
		INSERT INTO beneficiary_categories (name, variant, is_priority, hidden)
		VALUES ('ListTest Cat Unhidden', 'university', false, false)
		RETURNING id
	`).Scan(&unhiddenCatID)
	if err != nil {
		t.Fatalf("failed to insert unhidden cat: %v", err)
	}

	err = pool.QueryRow(context.Background(), `
		INSERT INTO beneficiary_categories (name, variant, is_priority, hidden)
		VALUES ('ListTest Cat Hidden', 'shelter', false, true)
		RETURNING id
	`).Scan(&hiddenCatID)
	if err != nil {
		t.Fatalf("failed to insert hidden cat: %v", err)
	}

	// Helper to create test donations
	createTestDonation := func(sID uuid.UUID, status string, hideFromPub, hideSpon bool, eventAt time.Time, quota, heroQuota, remain int32, address string) uuid.UUID {
		var donationID uuid.UUID
		err := pool.QueryRow(context.Background(), `
			INSERT INTO donations (sponsor_id, created_by, event_at, quota, hero_quota, remain, address, maps, message, status, hide_from_public, hide_sponsor)
			VALUES ($1, '00000000-0000-0000-0000-000000000001', $2, $3, $4, $5, $6, 'https://maps.example.com', 'ListTest Message', $7, $8, $9)
			RETURNING id
		`, sID, eventAt, quota, heroQuota, remain, address, status, hideFromPub, hideSpon).Scan(&donationID)
		if err != nil {
			t.Fatalf("failed to insert test donation: %v", err)
		}

		// Attach food
		_, err = pool.Exec(context.Background(), `
			INSERT INTO foods (donation_id, food_item_id, quantity, unit)
			VALUES ($1, $2, 10.00, 'portion')
		`, donationID, foodItemID)
		if err != nil {
			t.Fatalf("failed to insert test food: %v", err)
		}

		// Attach unhidden category and hidden category
		_, err = pool.Exec(context.Background(), `
			INSERT INTO donation_target (donation_id, beneficiary_category_id)
			VALUES ($1, $2), ($1, $3)
		`, donationID, unhiddenCatID, hiddenCatID)
		if err != nil {
			t.Fatalf("failed to insert test targets: %v", err)
		}

		return donationID
	}

	// Create diverse donations for list testing
	now := time.Now()
	// Draft donation
	_ = createTestDonation(unhiddenSponsorID, "draft", false, false, now.Add(24*time.Hour), 20, 10, 10, "Jl. Magelang KM 5")
	// Hidden open donation
	_ = createTestDonation(unhiddenSponsorID, "open", true, false, now.Add(36*time.Hour), 20, 10, 10, "Jl. Solo KM 9")
	// Unhidden open donation with unhidden sponsor
	_ = createTestDonation(unhiddenSponsorID, "open", false, false, now.Add(12*time.Hour), 30, 15, 15, "Jl. Kaliurang KM 8")
	// Closed donation (auto-closed, remain = 0)
	_ = createTestDonation(unhiddenSponsorID, "closed", false, false, now.Add(18*time.Hour), 20, 10, 0, "Jl. Palagan No. 12")
	// Open donation with hidden sponsor
	_ = createTestDonation(hiddenSponsorID, "open", false, false, now.Add(48*time.Hour), 20, 10, 10, "Jl. Gejayan No. 50")
	// Open donation with hide_sponsor = true
	_ = createTestDonation(unhiddenSponsorID, "open", false, true, now.Add(60*time.Hour), 20, 10, 10, "Jl. Ringroad Utara")
	// Completed donation within past 72h
	_ = createTestDonation(unhiddenSponsorID, "completed", false, false, now.Add(-24*time.Hour), 20, 10, 0, "Jl. Bantul KM 3")
	// Completed donation older than 72h
	_ = createTestDonation(unhiddenSponsorID, "completed", false, false, now.Add(-96*time.Hour), 20, 10, 0, "Jl. Parangtritis KM 10")

	t.Run("Staff lists donations with pagination and search", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/donations?page=1&limit=5", nil)
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.ListDonationsHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d. Body: %s", rec.Code, rec.Body.String())
		}

		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp.Meta == nil || resp.Meta.Page != 1 || resp.Meta.Limit != 5 {
			t.Errorf("expected page 1 limit 5 meta, got %+v", resp.Meta)
		}
		if resp.Meta.Total < 8 {
			t.Errorf("expected at least 8 total donations for staff, got %d", resp.Meta.Total)
		}
	})

	t.Run("Staff filter by status=draft returns only draft donations", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/donations?status=draft", nil)
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.ListDonationsHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d", rec.Code)
		}

		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		dataBytes, _ := json.Marshal(resp.Data)
		var donations []DonationStaffResponse
		_ = json.Unmarshal(dataBytes, &donations)

		for _, d := range donations {
			if d.Status != "draft" {
				t.Errorf("expected all donations to be draft, found status: %s", d.Status)
			}
		}
	})

	t.Run("Staff search filter matches sponsor name or address", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/donations?search=Gejayan", nil)
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.ListDonationsHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d", rec.Code)
		}

		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		dataBytes, _ := json.Marshal(resp.Data)
		var donations []DonationStaffResponse
		_ = json.Unmarshal(dataBytes, &donations)

		if len(donations) == 0 {
			t.Error("expected at least 1 donation matching 'Gejayan'")
		}
	})

	t.Run("Staff invalid status returns 400 VAL_001", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/donations?status=invalid_status", nil)
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.ListDonationsHandler(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 Bad Request, got %d", rec.Code)
		}
		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp.Code != "VAL_001" {
			t.Errorf("expected code VAL_001, got %s", resp.Code)
		}
	})

	t.Run("Public lists active distributions with privacy masking and full badges", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/donations", nil) // Public / default open
		rec := httptest.NewRecorder()

		h.ListDonationsHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d. Body: %s", rec.Code, rec.Body.String())
		}

		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		dataBytes, _ := json.Marshal(resp.Data)
		var donations []DonationPublicResponse
		_ = json.Unmarshal(dataBytes, &donations)

		for _, d := range donations {
			if d.Status != "open" && d.Status != "closed" {
				t.Errorf("public active list must only contain open or closed donations, got: %s", d.Status)
			}
			// Category shielding check
			for _, tg := range d.Targets {
				if tg.BeneficiaryCategoryID != nil && *tg.BeneficiaryCategoryID == hiddenCatID.String() {
					t.Errorf("public list leaked hidden category %s", hiddenCatID.String())
				}
			}
			// Full badge check: strictly hero_quota > 0 && remain == 0
			if d.HeroQuota > 0 && d.Remain == 0 {
				if !d.IsFull {
					t.Errorf("expected is_full: true for donation %s (hero_quota: %d, remain: %d)", d.ID, d.HeroQuota, d.Remain)
				}
			} else {
				if d.IsFull {
					t.Errorf("expected is_full: false for donation %s (hero_quota: %d, remain: %d)", d.ID, d.HeroQuota, d.Remain)
				}
			}
		}
	})

	t.Run("Public lists past distributions completed within past days window", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/donations?status=completed", nil)
		rec := httptest.NewRecorder()

		h.ListDonationsHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d. Body: %s", rec.Code, rec.Body.String())
		}

		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		dataBytes, _ := json.Marshal(resp.Data)
		var donations []DonationPublicResponse
		_ = json.Unmarshal(dataBytes, &donations)

		cutoff := time.Now().Add(-cfg.Donation.PastDaysWindow)
		for _, d := range donations {
			if d.Status != "completed" {
				t.Errorf("expected completed status, got: %s", d.Status)
			}
			parsedTime, _ := time.Parse(time.RFC3339, d.EventAt)
			if parsedTime.Before(cutoff) {
				t.Errorf("public past list returned donation older than cutoff window: %s", d.EventAt)
			}
		}
	})

	t.Run("Public invalid status filter returns 400 VAL_001", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/donations?status=draft", nil)
		rec := httptest.NewRecorder()

		h.ListDonationsHandler(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 Bad Request, got %d", rec.Code)
		}
		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp.Code != "VAL_001" {
			t.Errorf("expected code VAL_001, got %s", resp.Code)
		}
	})

	t.Run("Filter by sponsor_id returns only donations from target sponsor", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/donations?sponsor_id=%s", unhiddenSponsorID.String()), nil)
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.ListDonationsHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d. Body: %s", rec.Code, rec.Body.String())
		}

		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		dataBytes, _ := json.Marshal(resp.Data)
		var donations []DonationStaffResponse
		_ = json.Unmarshal(dataBytes, &donations)

		if len(donations) == 0 {
			t.Fatalf("expected at least 1 donation for unhidden sponsor, got 0")
		}
		for _, d := range donations {
			if d.Sponsor.ID != unhiddenSponsorID.String() {
				t.Errorf("expected sponsor ID %s, got %s", unhiddenSponsorID.String(), d.Sponsor.ID)
			}
		}
	})

	t.Run("Filter by sponsor_id and status=draft composes accurately", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/donations?sponsor_id=%s&status=draft", unhiddenSponsorID.String()), nil)
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.ListDonationsHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d. Body: %s", rec.Code, rec.Body.String())
		}

		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		dataBytes, _ := json.Marshal(resp.Data)
		var donations []DonationStaffResponse
		_ = json.Unmarshal(dataBytes, &donations)

		for _, d := range donations {
			if d.Sponsor.ID != unhiddenSponsorID.String() {
				t.Errorf("expected sponsor ID %s, got %s", unhiddenSponsorID.String(), d.Sponsor.ID)
			}
			if d.Status != "draft" {
				t.Errorf("expected status 'draft', got %s", d.Status)
			}
		}
	})

	t.Run("Filter by malformed sponsor_id returns 400 VAL_001", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/donations?sponsor_id=not-a-valid-uuid", nil)
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.ListDonationsHandler(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 Bad Request, got %d", rec.Code)
		}
		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp.Code != "VAL_001" {
			t.Errorf("expected code VAL_001, got %s", resp.Code)
		}
	})

	t.Run("Filter by non-existent sponsor_id returns 200 with empty array", func(t *testing.T) {
		nonExistentUUID := uuid.NewString()
		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/donations?sponsor_id=%s", nonExistentUUID), nil)
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()

		h.ListDonationsHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d", rec.Code)
		}
		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		dataBytes, _ := json.Marshal(resp.Data)
		var donations []DonationStaffResponse
		_ = json.Unmarshal(dataBytes, &donations)

		if len(donations) != 0 {
			t.Errorf("expected 0 donations, got %d", len(donations))
		}
		if resp.Meta.Total != 0 {
			t.Errorf("expected total 0, got %d", resp.Meta.Total)
		}
	})
}

func TestSoftDeletedSponsorMasking(t *testing.T) {
	pool := getTestPool(t)
	defer pool.Close()

	cfg := config.LoadConfig()
	h := NewDonationHandler(pool, &cfg)

	defer func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM donations WHERE message LIKE 'SoftDeleteTest%'")
		_, _ = pool.Exec(context.Background(), "DELETE FROM sponsors WHERE name LIKE 'SoftDelete Sponsor%'")
		_, _ = pool.Exec(context.Background(), "DELETE FROM beneficiary_categories WHERE name LIKE 'SoftDelete Cat%'")
		_, _ = pool.Exec(context.Background(), "DELETE FROM food_items WHERE name LIKE 'SoftDelete %'")
	}()

	catName := "SoftDelete Cat " + uuid.NewString()[:8]
	var catID uuid.UUID
	err := pool.QueryRow(context.Background(), "INSERT INTO beneficiary_categories (name, variant) VALUES ($1, 'other') RETURNING id", catName).Scan(&catID)
	if err != nil {
		t.Fatalf("failed to insert category: %v", err)
	}

	foodName := "SoftDelete Rice Box " + uuid.NewString()[:8]
	var foodItemID int32
	err = pool.QueryRow(context.Background(), "INSERT INTO food_items (name) VALUES ($1) RETURNING id", foodName).Scan(&foodItemID)
	if err != nil {
		t.Fatalf("failed to insert food item: %v", err)
	}

	sponsorName := "SoftDelete Sponsor " + uuid.NewString()[:8]
	var sponsorID uuid.UUID
	err = pool.QueryRow(context.Background(),
		"INSERT INTO sponsors (name, variant, email, phone, address, hidden, hide_donations) VALUES ($1, 'company', 'soft@sponsor.org', '62811223344', 'Jl. Kaliurang', false, false) RETURNING id",
		sponsorName,
	).Scan(&sponsorID)
	if err != nil {
		t.Fatalf("failed to insert sponsor: %v", err)
	}

	var donationID uuid.UUID
	msg := "SoftDeleteTest Event"
	err = pool.QueryRow(context.Background(),
		"INSERT INTO donations (sponsor_id, created_by, event_at, quota, hero_quota, remain, message, status, hide_from_public, hide_sponsor) VALUES ($1, '00000000-0000-0000-0000-000000000001', NOW() + INTERVAL '24 hours', 20, 10, 10, $2, 'open', false, false) RETURNING id",
		sponsorID, msg,
	).Scan(&donationID)
	if err != nil {
		t.Fatalf("failed to insert donation: %v", err)
	}

	_, _ = pool.Exec(context.Background(), "INSERT INTO foods (donation_id, food_item_id, quantity, unit) VALUES ($1, $2, 5, 'portion')", donationID, foodItemID)
	_, _ = pool.Exec(context.Background(), "INSERT INTO donation_target (donation_id, beneficiary_category_id) VALUES ($1, $2)", donationID, catID)

	// Before soft delete: Public detail sees real name
	{
		req := httptest.NewRequest(http.MethodGet, "/api/v1/donations/"+donationID.String(), nil)
		req.SetPathValue("id", donationID.String())
		rec := httptest.NewRecorder()
		h.GetDonationByIDHandler(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK before delete, got %d", rec.Code)
		}
		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		dataBytes, _ := json.Marshal(resp.Data)
		var pubResp DonationPublicResponse
		_ = json.Unmarshal(dataBytes, &pubResp)
		if pubResp.Sponsor.Name != sponsorName {
			t.Errorf("expected real sponsor name %s before soft delete, got %s", sponsorName, pubResp.Sponsor.Name)
		}
		if pubResp.Sponsor.ID == nil || *pubResp.Sponsor.ID != sponsorID.String() {
			t.Errorf("expected sponsor ID %s before soft delete, got %v", sponsorID.String(), pubResp.Sponsor.ID)
		}
	}

	// Soft-delete the sponsor
	_, err = pool.Exec(context.Background(), "UPDATE sponsors SET deleted_at = NOW() WHERE id = $1", sponsorID)
	if err != nil {
		t.Fatalf("failed to soft-delete sponsor: %v", err)
	}

	// After soft delete: Public detail masks sponsor
	{
		req := httptest.NewRequest(http.MethodGet, "/api/v1/donations/"+donationID.String(), nil)
		req.SetPathValue("id", donationID.String())
		rec := httptest.NewRecorder()
		h.GetDonationByIDHandler(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK after delete, got %d", rec.Code)
		}
		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		dataBytes, _ := json.Marshal(resp.Data)
		var pubResp DonationPublicResponse
		_ = json.Unmarshal(dataBytes, &pubResp)
		if pubResp.Sponsor.Name != "Generous sponsor" {
			t.Errorf("expected masked sponsor name 'Generous sponsor' after soft delete, got %s", pubResp.Sponsor.Name)
		}
		if pubResp.Sponsor.ID != nil {
			t.Errorf("expected nil sponsor ID after soft delete, got %v", pubResp.Sponsor.ID)
		}
		if pubResp.Sponsor.Logo != nil {
			t.Errorf("expected nil sponsor logo after soft delete, got %v", pubResp.Sponsor.Logo)
		}
	}

	// After soft delete: Public list masks sponsor
	{
		req := httptest.NewRequest(http.MethodGet, "/api/v1/donations", nil)
		rec := httptest.NewRecorder()
		h.ListDonationsHandler(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for public list, got %d", rec.Code)
		}
		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		dataBytes, _ := json.Marshal(resp.Data)
		var list []DonationPublicResponse
		_ = json.Unmarshal(dataBytes, &list)
		found := false
		for _, item := range list {
			if item.ID == donationID.String() {
				found = true
				if item.Sponsor.Name != "Generous sponsor" {
					t.Errorf("expected masked sponsor in public list, got %s", item.Sponsor.Name)
				}
				if item.Sponsor.ID != nil {
					t.Errorf("expected nil sponsor ID in public list, got %v", item.Sponsor.ID)
				}
			}
		}
		if !found {
			t.Errorf("donation %s not found in public list", donationID.String())
		}
	}

	// After soft delete: Staff detail sees real name + is_deleted = true
	{
		req := httptest.NewRequest(http.MethodGet, "/api/v1/donations/"+donationID.String(), nil)
		req.SetPathValue("id", donationID.String())
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()
		h.GetDonationByIDHandler(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for staff detail, got %d", rec.Code)
		}
		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		dataBytes, _ := json.Marshal(resp.Data)
		var staffResp DonationStaffResponse
		_ = json.Unmarshal(dataBytes, &staffResp)
		if staffResp.Sponsor.Name != sponsorName {
			t.Errorf("expected staff to see real sponsor name %s, got %s", sponsorName, staffResp.Sponsor.Name)
		}
		if !staffResp.Sponsor.IsDeleted {
			t.Errorf("expected staff to see is_deleted = true, got %v", staffResp.Sponsor.IsDeleted)
		}
	}

	// After soft delete: Staff list sees real name + is_deleted = true
	{
		req := httptest.NewRequest(http.MethodGet, "/api/v1/donations/staff", nil)
		req = setStaffAuth(req)
		rec := httptest.NewRecorder()
		h.ListDonationsHandler(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for staff list, got %d", rec.Code)
		}
		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		dataBytes, _ := json.Marshal(resp.Data)
		var list []DonationStaffResponse
		_ = json.Unmarshal(dataBytes, &list)
		found := false
		for _, item := range list {
			if item.ID == donationID.String() {
				found = true
				if item.Sponsor.Name != sponsorName {
					t.Errorf("expected staff list to see real sponsor name %s, got %s", sponsorName, item.Sponsor.Name)
				}
				if !item.Sponsor.IsDeleted {
					t.Errorf("expected staff list to see is_deleted = true, got %v", item.Sponsor.IsDeleted)
				}
			}
		}
		if !found {
			t.Errorf("donation %s not found in staff list", donationID.String())
		}
	}
}

func TestDonationPayloadParityAndPaginationBoundaries(t *testing.T) {
	pool := getTestPool(t)
	defer pool.Close()

	cfg := config.LoadConfig()
	h := NewDonationHandler(pool, &cfg)
	ctx := context.Background()

	t.Run("Payload parity between anonymous visitor and hero caller", func(t *testing.T) {
		var sponsorID uuid.UUID
		err := pool.QueryRow(ctx, `
			INSERT INTO sponsors (name, email, phone, variant, hidden)
			VALUES ('Parity Sponsor', 'parity@example.com', '081234567899', 'company', true)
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
				$1, $2, 40, 20, 20,
				'Parity Address', 'Parity Message', 'open', FALSE, FALSE
			) RETURNING id;
		`, sponsorID, futureTime).Scan(&donationID)
		if err != nil {
			t.Fatalf("failed to insert donation: %v", err)
		}

		// 1. Anonymous request
		reqAnon := httptest.NewRequest(http.MethodGet, "/api/v1/donations/"+donationID.String(), nil)
		reqAnon.SetPathValue("id", donationID.String())
		recAnon := httptest.NewRecorder()
		h.GetDonationByIDHandler(recAnon, reqAnon)
		if recAnon.Code != http.StatusOK {
			t.Fatalf("expected 200 for anonymous, got %d", recAnon.Code)
		}

		// 2. Hero request
		reqHero := httptest.NewRequest(http.MethodGet, "/api/v1/donations/"+donationID.String(), nil)
		reqHero.SetPathValue("id", donationID.String())
		reqHero = setHeroAuth(reqHero)
		recHero := httptest.NewRecorder()
		h.GetDonationByIDHandler(recHero, reqHero)
		if recHero.Code != http.StatusOK {
			t.Fatalf("expected 200 for hero, got %d", recHero.Code)
		}

		var respAnon, respHero map[string]any
		_ = json.Unmarshal(recAnon.Body.Bytes(), &respAnon)
		_ = json.Unmarshal(recHero.Body.Bytes(), &respHero)

		dataAnon := respAnon["data"].(map[string]any)
		dataHero := respHero["data"].(map[string]any)

		if len(dataAnon) != len(dataHero) {
			t.Errorf("expected key count parity, got anon=%d hero=%d", len(dataAnon), len(dataHero))
		}
		for k, vAnon := range dataAnon {
			vHero, exists := dataHero[k]
			if !exists {
				t.Errorf("key %s missing in hero response", k)
			}
			if k == "sponsor" {
				sAnon := vAnon.(map[string]any)
				sHero := vHero.(map[string]any)
				if sAnon["name"] != "Generous sponsor" || sHero["name"] != "Generous sponsor" {
					t.Errorf("expected both to mask sponsor to 'Generous sponsor', got anon=%v hero=%v", sAnon["name"], sHero["name"])
				}
				if sAnon["id"] != nil || sHero["id"] != nil {
					t.Errorf("expected both to have nil sponsor ID, got anon=%v hero=%v", sAnon["id"], sHero["id"])
				}
			}
		}
	})

	t.Run("Pagination boundaries: page beyond last page returns empty array", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/donations?page=9999&limit=10", nil)
		rec := httptest.NewRecorder()
		h.ListDonationsHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d", rec.Code)
		}
		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		dataBytes, _ := json.Marshal(resp.Data)
		var list []DonationPublicResponse
		_ = json.Unmarshal(dataBytes, &list)

		if len(list) != 0 {
			t.Errorf("expected empty array for page 9999, got %d items", len(list))
		}
		if resp.Meta == nil || resp.Meta.Page != 9999 {
			t.Errorf("expected meta.page=9999, got %+v", resp.Meta)
		}
	})

	t.Run("Pagination boundaries: limit above max is capped dynamically", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/donations?page=1&limit=500", nil)
		rec := httptest.NewRecorder()
		h.ListDonationsHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d", rec.Code)
		}
		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)

		if resp.Meta == nil || resp.Meta.Limit != cfg.AppConfig.MaxLimit {
			t.Errorf("expected meta.limit to be capped at %d, got %+v", cfg.AppConfig.MaxLimit, resp.Meta)
		}
	})
}

func TestGlobalDonationStatsHandler(t *testing.T) {
	t.Parallel()
	pool := getTestPool(t)
	defer pool.Close()

	cfg := config.LoadConfig()
	h := NewDonationHandler(pool, &cfg)

	t.Run("public caller gets 200 OK with global statistics", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/donations/stats", nil)
		rec := httptest.NewRecorder()

		h.GetGlobalDonationStatsHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
		}

		var resp response.Response
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to unmarshal response: %v", err)
		}

		dataBytes, _ := json.Marshal(resp.Data)
		var stats GlobalDonationStatsResponse
		if err := json.Unmarshal(dataBytes, &stats); err != nil {
			t.Fatalf("failed to unmarshal global stats data: %v", err)
		}

		// Numbers should be non-negative valid values
		if stats.TotalDonationsCompleted < 0 {
			t.Errorf("expected non-negative completed donations, got %d", stats.TotalDonationsCompleted)
		}
		if stats.TotalSponsorsActive < 0 {
			t.Errorf("expected non-negative active sponsors, got %d", stats.TotalSponsorsActive)
		}
		if stats.TotalBeneficiariesServed < 0 {
			t.Errorf("expected non-negative beneficiaries served, got %d", stats.TotalBeneficiariesServed)
		}
	})
}
