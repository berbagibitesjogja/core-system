package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/berbagibitesjogja/core-system/internal/auth"
	"github.com/berbagibitesjogja/core-system/internal/config"
	"github.com/berbagibitesjogja/core-system/internal/middleware"
	"github.com/berbagibitesjogja/core-system/internal/response"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

var testUserPhoneSeq atomic.Int64

func init() {
	testUserPhoneSeq.Store(time.Now().UnixNano() % 100000000)
}

func createTestUser(t *testing.T, pool *pgxpool.Pool, email, name, pfpExt string, isHero bool) uuid.UUID {
	t.Helper()
	var userID uuid.UUID
	phone := fmt.Sprintf("6282%08d", testUserPhoneSeq.Add(1)%100000000)

	var pfpParam *string
	if pfpExt != "" {
		pfpParam = &pfpExt
	}

	err := pool.QueryRow(context.Background(), `
		INSERT INTO users (email, name, phone_number, pfp_external_url, is_active, email_verified_at)
		VALUES ($1, $2, $3, $4, true, NOW())
		RETURNING id
	`, email, name, phone, pfpParam).Scan(&userID)
	if err != nil {
		t.Fatalf("failed to insert test user %s: %v", email, err)
	}

	if isHero {
		_, err = pool.Exec(context.Background(), `
			INSERT INTO heroes (user_id)
			VALUES ($1)
		`, userID)
		if err != nil {
			t.Fatalf("failed to insert test hero %s: %v", email, err)
		}
	}

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM users WHERE id = $1", userID)
	})

	return userID
}

func setUserClaims(r *http.Request, userID uuid.UUID, email, role string, divisionID int32, isStaff, isHero bool) *http.Request {
	claims := &auth.Claims{
		UserID:     userID,
		Email:      email,
		Role:       role,
		DivisionID: divisionID,
		IsStaff:    isStaff,
		IsHero:     isHero,
	}
	return r.WithContext(middleware.WithClaims(r.Context(), claims))
}

func TestUserSelfProfile(t *testing.T) {
	pool := getTestPool(t)
	defer pool.Close()

	cfg := config.LoadConfig()
	h := NewUserHandler(pool, &cfg)

	uid := uuid.NewString()[:8]

	// 1. Staff user with no pfp
	staffEmail := fmt.Sprintf("staff_me_%s@example.com", uid)
	staffID := createTestStaffUser(t, pool, staffEmail, "Staff Self Tester", "staff", 1)

	// 2. Hero user with external Google pfp
	heroEmail := fmt.Sprintf("hero_me_%s@example.com", uid)
	heroID := createTestUser(t, pool, heroEmail, "Hero Self Tester", "https://lh3.googleusercontent.com/avatar123", true)

	// 3. User with direct profile_pic file UUID
	pfpUserEmail := fmt.Sprintf("pfp_user_%s@example.com", uid)
	var fileUUID uuid.UUID
	err := pool.QueryRow(context.Background(), `
		INSERT INTO files (storage_bucket, storage_key, status, mime_type, size_bytes)
		VALUES ('avatars', $1, 'uploaded', 'image/png', 1024)
		RETURNING id
	`, fmt.Sprintf("keys/avatar_%s.png", uid)).Scan(&fileUUID)
	if err != nil {
		t.Fatalf("failed to insert test file: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM files WHERE id = $1", fileUUID)
	})

	pfpUserID := createTestUser(t, pool, pfpUserEmail, "PFP Self Tester", "https://lh3.googleusercontent.com/fallback", false)
	_, err = pool.Exec(context.Background(), "UPDATE users SET profile_pic = $1 WHERE id = $2", fileUUID, pfpUserID)
	if err != nil {
		t.Fatalf("failed to set profile_pic: %v", err)
	}

	t.Run("GET /users/me: Staff user retrieves profile including staff role and division", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
		req = setUserClaims(req, staffID, staffEmail, "staff", 1, true, false)
		rec := httptest.NewRecorder()

		h.GetMyProfileHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d. Body: %s", rec.Code, rec.Body.String())
		}

		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		dataBytes, _ := json.Marshal(resp.Data)
		var prof UserSelfProfileResponse
		_ = json.Unmarshal(dataBytes, &prof)

		if prof.Email != staffEmail {
			t.Errorf("expected email %s, got %s", staffEmail, prof.Email)
		}
		if prof.Role == nil || *prof.Role != "staff" {
			t.Errorf("expected role 'staff', got %v", prof.Role)
		}
		if prof.DivisionID == nil || *prof.DivisionID != 1 {
			t.Errorf("expected division_id 1, got %v", prof.DivisionID)
		}
		if prof.ProfilePic != nil {
			t.Errorf("expected profile_pic nil, got %v", prof.ProfilePic)
		}
	})

	t.Run("GET /users/me: Hero user retrieves profile with Google external pfp", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
		req = setUserClaims(req, heroID, heroEmail, "", 0, false, true)
		rec := httptest.NewRecorder()

		h.GetMyProfileHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d. Body: %s", rec.Code, rec.Body.String())
		}

		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		dataBytes, _ := json.Marshal(resp.Data)
		var prof UserSelfProfileResponse
		_ = json.Unmarshal(dataBytes, &prof)

		if !prof.IsHero {
			t.Errorf("expected is_hero=true")
		}
		if prof.ProfilePic == nil || *prof.ProfilePic != "https://lh3.googleusercontent.com/avatar123" {
			t.Errorf("expected Google external pfp url, got %v", prof.ProfilePic)
		}
	})

	t.Run("GET /users/me: Uploaded profile_pic UUID takes priority over pfp_external_url", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
		req = setUserClaims(req, pfpUserID, pfpUserEmail, "", 0, false, false)
		rec := httptest.NewRecorder()

		h.GetMyProfileHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d. Body: %s", rec.Code, rec.Body.String())
		}

		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		dataBytes, _ := json.Marshal(resp.Data)
		var prof UserSelfProfileResponse
		_ = json.Unmarshal(dataBytes, &prof)

		if prof.ProfilePic == nil || *prof.ProfilePic != fileUUID.String() {
			t.Errorf("expected profile_pic file UUID %s, got %v", fileUUID.String(), prof.ProfilePic)
		}
	})

	t.Run("PATCH /users/me: Updates name, phone, bio, and address -> 200 OK", func(t *testing.T) {
		newPhone := fmt.Sprintf("6283%08d", testUserPhoneSeq.Add(1)%100000000)
		body := map[string]interface{}{
			"name":         "Updated Self Name",
			"phone_number": newPhone,
			"bio":          "Passionate food rescuer and environmentalist",
			"address":      "Jl. Kaliurang KM 5, Sleman, DIY",
		}
		bodyBytes, _ := json.Marshal(body)

		req := httptest.NewRequest(http.MethodPatch, "/api/v1/users/me", bytes.NewReader(bodyBytes))
		req = setUserClaims(req, staffID, staffEmail, "staff", 1, true, false)
		rec := httptest.NewRecorder()

		h.UpdateMyProfileHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d. Body: %s", rec.Code, rec.Body.String())
		}

		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		dataBytes, _ := json.Marshal(resp.Data)
		var prof UserSelfProfileResponse
		_ = json.Unmarshal(dataBytes, &prof)

		if prof.Name != "Updated Self Name" {
			t.Errorf("expected name 'Updated Self Name', got %s", prof.Name)
		}
		if prof.PhoneNumber == nil || *prof.PhoneNumber != newPhone {
			t.Errorf("expected phone %s, got %v", newPhone, prof.PhoneNumber)
		}
		if prof.Bio == nil || *prof.Bio != "Passionate food rescuer and environmentalist" {
			t.Errorf("expected bio updated, got %v", prof.Bio)
		}
		if prof.Address == nil || *prof.Address != "Jl. Kaliurang KM 5, Sleman, DIY" {
			t.Errorf("expected address updated, got %v", prof.Address)
		}
	})

	t.Run("PATCH /users/me: Nullifying/clearing fields works cleanly", func(t *testing.T) {
		body := map[string]interface{}{
			"bio":     "",
			"address": nil,
		}
		bodyBytes, _ := json.Marshal(body)

		req := httptest.NewRequest(http.MethodPatch, "/api/v1/users/me", bytes.NewReader(bodyBytes))
		req = setUserClaims(req, staffID, staffEmail, "staff", 1, true, false)
		rec := httptest.NewRecorder()

		h.UpdateMyProfileHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d. Body: %s", rec.Code, rec.Body.String())
		}

		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		dataBytes, _ := json.Marshal(resp.Data)
		var prof UserSelfProfileResponse
		_ = json.Unmarshal(dataBytes, &prof)

		if prof.Bio != nil {
			t.Errorf("expected bio to be nil, got %v", prof.Bio)
		}
		if prof.Address != nil {
			t.Errorf("expected address to be nil, got %v", prof.Address)
		}
		// Existing name and phone must remain intact
		if prof.Name != "Updated Self Name" {
			t.Errorf("expected name preserved, got %s", prof.Name)
		}
	})

	t.Run("Validation: Empty name fails with 400 VAL_001", func(t *testing.T) {
		body := map[string]interface{}{
			"name": "   ",
		}
		bodyBytes, _ := json.Marshal(body)

		req := httptest.NewRequest(http.MethodPatch, "/api/v1/users/me", bytes.NewReader(bodyBytes))
		req = setUserClaims(req, staffID, staffEmail, "staff", 1, true, false)
		rec := httptest.NewRecorder()

		h.UpdateMyProfileHandler(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 Bad Request, got %d", rec.Code)
		}
	})

	t.Run("Validation: Phone exceeding 20 chars fails with 400 VAL_001", func(t *testing.T) {
		body := map[string]interface{}{
			"phone_number": "6281234567890123456789", // 22 chars
		}
		bodyBytes, _ := json.Marshal(body)

		req := httptest.NewRequest(http.MethodPatch, "/api/v1/users/me", bytes.NewReader(bodyBytes))
		req = setUserClaims(req, staffID, staffEmail, "staff", 1, true, false)
		rec := httptest.NewRecorder()

		h.UpdateMyProfileHandler(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 Bad Request, got %d", rec.Code)
		}
	})

	t.Run("Validation: Bio exceeding 500 chars fails with 400 VAL_001", func(t *testing.T) {
		body := map[string]interface{}{
			"bio": strings.Repeat("A", 501),
		}
		bodyBytes, _ := json.Marshal(body)

		req := httptest.NewRequest(http.MethodPatch, "/api/v1/users/me", bytes.NewReader(bodyBytes))
		req = setUserClaims(req, staffID, staffEmail, "staff", 1, true, false)
		rec := httptest.NewRecorder()

		h.UpdateMyProfileHandler(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 Bad Request, got %d", rec.Code)
		}
	})

	t.Run("Integrity: Duplicate phone collision returns 400 VAL_002", func(t *testing.T) {
		var heroPhone string
		err := pool.QueryRow(context.Background(), "SELECT phone_number FROM users WHERE id = $1", heroID).Scan(&heroPhone)
		if err != nil || heroPhone == "" {
			t.Fatalf("failed to query hero phone: %v", err)
		}

		body := map[string]interface{}{
			"phone_number": heroPhone,
		}
		bodyBytes, _ := json.Marshal(body)

		req := httptest.NewRequest(http.MethodPatch, "/api/v1/users/me", bytes.NewReader(bodyBytes))
		req = setUserClaims(req, staffID, staffEmail, "staff", 1, true, false)
		rec := httptest.NewRecorder()

		h.UpdateMyProfileHandler(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 Bad Request, got %d. Body: %s", rec.Code, rec.Body.String())
		}
		var resp response.Response
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp.Code != "VAL_002" {
			t.Errorf("expected code VAL_002, got %s", resp.Code)
		}
	})
}
