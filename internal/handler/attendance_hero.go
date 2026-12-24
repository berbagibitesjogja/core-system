package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/berbagibitesjogja/core-system/internal/config"
	"github.com/berbagibitesjogja/core-system/internal/dbgen"
	"github.com/berbagibitesjogja/core-system/internal/middleware"
	"github.com/berbagibitesjogja/core-system/internal/response"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AttendanceHandler struct {
	pool    *pgxpool.Pool
	cfg     *config.Config
	queries *dbgen.Queries
}

func NewAttendanceHandler(pool *pgxpool.Pool, cfg *config.Config) *AttendanceHandler {
	return &AttendanceHandler{
		pool:    pool,
		cfg:     cfg,
		queries: dbgen.New(pool),
	}
}

func formatWindowDuration(d time.Duration) string {
	if d <= 0 {
		return "0 minutes"
	}
	if d%time.Hour == 0 {
		h := int(d / time.Hour)
		if h == 1 {
			return "1 hour"
		}
		return fmt.Sprintf("%d hours", h)
	}
	if d < time.Hour && d%time.Minute == 0 {
		m := int(d / time.Minute)
		if m == 1 {
			return "1 minute"
		}
		return fmt.Sprintf("%d minutes", m)
	}
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		return strings.TrimSuffix(s, "0s")
	}
	return s
}

type MarkAttendanceRequest struct {
	Status string  `json:"status"`
	Notes  *string `json:"notes,omitempty"`
}

type LiftBanRequest struct {
	Note *string `json:"note,omitempty"`
}

type CreateManualBanRequest struct {
	Scope         string `json:"scope"`
	DonationCount int32  `json:"donation_count"`
	Note          string `json:"note"`
}

type HeroAttendanceResponse struct {
	ID            uuid.UUID  `json:"id"`
	DonationID    uuid.UUID  `json:"donation_id"`
	HeroID        uuid.UUID  `json:"hero_id"`
	ClaimCode     string     `json:"claim_code"`
	Status        string     `json:"status"`
	CancelledLate bool       `json:"cancelled_late"`
	CancelledAt   *time.Time `json:"cancelled_at"`
	AttendedAt    *time.Time `json:"attended_at"`
	MarkedBy      *uuid.UUID `json:"marked_by"`
	Notes         *string    `json:"notes"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func toHeroAttendanceResponse(a dbgen.HeroAttendance) HeroAttendanceResponse {
	res := HeroAttendanceResponse{
		ID:            a.ID,
		DonationID:    a.DonationID,
		HeroID:        a.HeroID,
		ClaimCode:     a.ClaimCode,
		Status:        string(a.Status),
		CancelledLate: a.CancelledLate,
		CreatedAt:     a.CreatedAt,
		UpdatedAt:     a.UpdatedAt,
	}
	if a.CancelledAt.Valid {
		t := a.CancelledAt.Time
		res.CancelledAt = &t
	}
	if a.AttendedAt.Valid {
		t := a.AttendedAt.Time
		res.AttendedAt = &t
	}
	if a.MarkedBy.Valid {
		id := uuid.UUID(a.MarkedBy.Bytes)
		res.MarkedBy = &id
	}
	if a.Notes.Valid {
		res.Notes = &a.Notes.String
	}
	return res
}

type StaffAttendanceResponse struct {
	ID            int64      `json:"id"`
	WarSlotID     int64      `json:"war_slot_id"`
	StaffID       uuid.UUID  `json:"staff_id"`
	Status        string     `json:"status"`
	CancelledLate bool       `json:"cancelled_late"`
	CancelledAt   *time.Time `json:"cancelled_at"`
	AttendedAt    *time.Time `json:"attended_at"`
	MarkedBy      *uuid.UUID `json:"marked_by"`
	CheckinSource *string    `json:"checkin_source"`
	Notes         *string    `json:"notes"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func (h *AttendanceHandler) ListHeroAttendancesHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	donationIDStr := r.PathValue("id")
	donationID, err := uuid.Parse(donationIDStr)
	if err != nil {
		response.BadRequest(w, r, "VAL_002", "Invalid donation ID", nil)
		return
	}

	donExists, err := h.queries.DonationExists(ctx, donationID)
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to verify donation")
		return
	}
	if !donExists {
		response.NotFound(w, r, "Donation not found")
		return
	}

	page := 1
	limit := 20
	if pStr := r.URL.Query().Get("page"); pStr != "" {
		if p, err := strconv.Atoi(pStr); err == nil && p > 0 {
			page = p
		}
	}
	if lStr := r.URL.Query().Get("limit"); lStr != "" {
		if l, err := strconv.Atoi(lStr); err == nil && l > 0 && l <= 100 {
			limit = l
		}
	}
	offset := (page - 1) * limit

	statusFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	switch statusFilter {
	case "", "unmarked", "registered", "attended", "absent", "cancelled":
	default:
		response.BadRequest(w, r, "VAL_001", "Invalid status filter; must be one of unmarked, registered, attended, absent, cancelled", nil)
		return
	}

	unmarkedOnly := statusFilter == "unmarked"
	var statusParam dbgen.NullAttendanceStatus
	if statusFilter != "" && !unmarkedOnly {
		statusParam = dbgen.NullAttendanceStatus{
			AttendanceStatus: dbgen.AttendanceStatus(statusFilter),
			Valid:            true,
		}
	}

	totalItems32, err := h.queries.CountHeroAttendancesByDonation(ctx, dbgen.CountHeroAttendancesByDonationParams{
		DonationID:   donationID,
		UnmarkedOnly: unmarkedOnly,
		Status:       statusParam,
	})
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to count attendances")
		return
	}
	totalItems := int(totalItems32)

	totalPages := 0
	if totalItems > 0 {
		totalPages = int(math.Ceil(float64(totalItems) / float64(limit)))
	}

	rows, err := h.queries.ListHeroAttendancesByDonation(ctx, dbgen.ListHeroAttendancesByDonationParams{
		DonationID:   donationID,
		UnmarkedOnly: unmarkedOnly,
		Status:       statusParam,
		Offset:       int32(offset),
		Limit:        int32(limit),
	})
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to query attendances")
		return
	}

	items := make([]HeroAttendanceItem, 0, len(rows))
	for _, row := range rows {
		item := HeroAttendanceItem{
			ID:                      row.ID,
			DonationID:              row.DonationID,
			HeroID:                  row.HeroID,
			ClaimCode:               row.ClaimCode,
			HeroName:                row.HeroName,
			HeroEmail:               row.HeroEmail,
			Status:                  string(row.Status),
			CancelledLate: row.CancelledLate,
			CreatedAt:     row.CreatedAt,
			UpdatedAt:     row.UpdatedAt,
		}
		if row.BeneficiaryCategoryName != "" {
			catName := row.BeneficiaryCategoryName
			item.BeneficiaryCategoryName = &catName
		}
		if row.CancelledAt.Valid {
			t := row.CancelledAt.Time
			item.CancelledAt = &t
		}
		if row.AttendedAt.Valid {
			t := row.AttendedAt.Time
			item.AttendedAt = &t
		}
		if row.MarkedBy.Valid {
			u := uuid.UUID(row.MarkedBy.Bytes)
			item.MarkedBy = &u
		}
		if row.Notes.Valid {
			s := row.Notes.String
			item.Notes = &s
		}
		if row.HeroPhone.Valid {
			s := row.HeroPhone.String
			item.HeroPhone = &s
		}
		items = append(items, item)
	}

	meta := response.ResponseMeta{
		Page:       page,
		Limit:      limit,
		Total:      totalItems,
		TotalPages: totalPages,
	}
	response.PaginatedSuccess(w, http.StatusOK, "Hero attendances retrieved successfully", items, meta)
}

func (h *AttendanceHandler) MarkHeroAttendanceHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	claims, ok := middleware.GetClaims(ctx)
	if !ok || claims == nil || !claims.IsStaff {
		response.Forbidden(w, r, "Staff access required")
		return
	}

	donationIDStr := r.PathValue("id")
	donationID, err := uuid.Parse(donationIDStr)
	if err != nil {
		response.BadRequest(w, r, "VAL_002", "Invalid donation ID", nil)
		return
	}

	attendanceIDStr := r.PathValue("attendance_id")
	attendanceID, err := uuid.Parse(attendanceIDStr)
	if err != nil {
		response.BadRequest(w, r, "VAL_002", "Invalid attendance ID", nil)
		return
	}

	var req MarkAttendanceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.BadRequest(w, r, "VAL_001", "Invalid request body format", nil)
		return
	}

	newStatus := strings.ToLower(strings.TrimSpace(req.Status))
	if newStatus != "attended" && newStatus != "absent" {
		response.BadRequest(w, r, "VAL_001", "Status must be either 'attended' or 'absent'", nil)
		return
	}

	tx, err := h.pool.Begin(ctx)
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to begin transaction")
		return
	}
	defer tx.Rollback(ctx)

	qtx := h.queries.WithTx(tx)

	don, err := qtx.GetDonationForShare(ctx, donationID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.NotFound(w, r, "Donation not found")
			return
		}
		response.InternalServerError(w, r, err, "Failed to check donation")
		return
	}

	if don.Status == dbgen.DonationStatusDraft || don.Status == dbgen.DonationStatusCancelled {
		response.BadRequest(w, r, "VAL_002", "Attendance can only be marked for open, closed, or completed donations", nil)
		return
	}

	now := time.Now()
	if newStatus == "absent" && now.Before(don.EventAt) {
		response.BadRequest(w, r, "CANNOT_MARK_ABSENT_BEFORE_EVENT_START", "Cannot mark hero absent before the distribution event starts", nil)
		return
	}
	if newStatus == "attended" && now.Before(don.EventAt.Add(-h.cfg.War.HeroAttendanceWindowBefore)) {
		msg := fmt.Sprintf("Attendance check-in window opens %s prior to event time", formatWindowDuration(h.cfg.War.HeroAttendanceWindowBefore))
		response.BadRequest(w, r, "ATTENDANCE_WINDOW_NOT_OPEN", msg, nil)
		return
	}

	att, err := qtx.GetHeroAttendanceForMarkForUpdate(ctx, dbgen.GetHeroAttendanceForMarkForUpdateParams{
		ID:         attendanceID,
		DonationID: donationID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.NotFound(w, r, "Hero attendance record not found for this donation")
			return
		}
		response.InternalServerError(w, r, err, "Failed to lock attendance record")
		return
	}

	if att.Status == dbgen.AttendanceStatusCancelled {
		response.BadRequest(w, r, "VAL_002", "Cannot mark attendance for cancelled reservations", nil)
		return
	}

	notesVal := pgtype.Text{}
	if req.Notes != nil {
		notesVal = pgtype.Text{String: *req.Notes, Valid: true}
	}

	updated, err := qtx.MarkHeroAttendance(ctx, dbgen.MarkHeroAttendanceParams{
		ID:       attendanceID,
		Column2:  dbgen.AttendanceStatus(newStatus),
		MarkedBy: pgtype.UUID{Bytes: claims.UserID, Valid: true},
		Notes:    notesVal,
	})
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to mark attendance")
		return
	}

	if newStatus == "absent" {
		if att.Status != dbgen.AttendanceStatusAbsent {
			_, err = qtx.UpsertHeroBanOnAbsent(ctx, dbgen.UpsertHeroBanOnAbsentParams{
				UserID:                 att.HeroID,
				DonationID:             pgtype.UUID{Bytes: donationID, Valid: true},
				DonationCount:          int32(h.cfg.War.HeroBanEventCount),
				SourceHeroAttendanceID: pgtype.UUID{Bytes: attendanceID, Valid: true},
			})
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				response.InternalServerError(w, r, err, "Failed to record absence penalty")
				return
			}
		}
	} else if newStatus == "attended" {
		err = qtx.AutoLiftHeroBan(ctx, pgtype.UUID{Bytes: attendanceID, Valid: true})
		if err != nil {
			response.InternalServerError(w, r, err, "Failed to auto-lift attendance penalty")
			return
		}
	}

	if err := tx.Commit(ctx); err != nil {
		response.InternalServerError(w, r, err, "Failed to commit attendance update")
		return
	}

	response.Success(w, http.StatusOK, "Attendance marked successfully", toHeroAttendanceResponse(updated))
}

type MarkHeroAttendanceByCodeRequest struct {
	ClaimCode string  `json:"claim_code"`
	Notes     *string `json:"notes,omitempty"`
}

func (h *AttendanceHandler) MarkHeroAttendanceByCodeHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	claims, ok := middleware.GetClaims(ctx)
	if !ok || claims == nil || !claims.IsStaff {
		response.Forbidden(w, r, "Staff access required")
		return
	}

	donationID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		response.BadRequest(w, r, "VAL_002", "Invalid donation ID", nil)
		return
	}

	var req MarkHeroAttendanceByCodeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.BadRequest(w, r, "VAL_001", "Invalid JSON payload", nil)
		return
	}

	code := strings.ToUpper(strings.TrimSpace(req.ClaimCode))
	if code == "" {
		response.BadRequest(w, r, "VAL_001", "Validation failed", map[string]string{
			"claim_code": "Claim code is required",
		})
		return
	}
	if !strings.HasPrefix(code, "CLM-") {
		code = "CLM-" + code
	}

	tx, err := h.pool.Begin(ctx)
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to begin transaction")
		return
	}
	defer tx.Rollback(ctx)

	qtx := h.queries.WithTx(tx)

	don, err := qtx.GetDonationForShare(ctx, donationID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.NotFound(w, r, "Donation not found")
			return
		}
		response.InternalServerError(w, r, err, "Failed to check donation")
		return
	}

	if don.Status == dbgen.DonationStatusDraft || don.Status == dbgen.DonationStatusCancelled {
		response.BadRequest(w, r, "VAL_002", "Attendance can only be marked for open, closed, or completed donations", nil)
		return
	}

	if time.Now().Before(don.EventAt.Add(-h.cfg.War.HeroAttendanceWindowBefore)) {
		msg := fmt.Sprintf("Attendance check-in window opens %s prior to event time", formatWindowDuration(h.cfg.War.HeroAttendanceWindowBefore))
		response.BadRequest(w, r, "ATTENDANCE_WINDOW_NOT_OPEN", msg, nil)
		return
	}

	att, err := qtx.GetHeroAttendanceByClaimCodeForUpdate(ctx, dbgen.GetHeroAttendanceByClaimCodeForUpdateParams{
		DonationID: donationID,
		ClaimCode:  code,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.NotFound(w, r, "Hero attendance record not found for this claim code")
			return
		}
		response.InternalServerError(w, r, err, "Failed to lock attendance record")
		return
	}

	if att.Status == dbgen.AttendanceStatusCancelled {
		response.BadRequest(w, r, "VAL_002", "Cannot mark attendance for cancelled reservations", nil)
		return
	}

	notesVal := pgtype.Text{}
	if req.Notes != nil {
		notesVal = pgtype.Text{String: *req.Notes, Valid: true}
	}

	updated, err := qtx.MarkHeroAttendance(ctx, dbgen.MarkHeroAttendanceParams{
		ID:       att.ID,
		Column2:  dbgen.AttendanceStatusAttended,
		MarkedBy: pgtype.UUID{Bytes: claims.UserID, Valid: true},
		Notes:    notesVal,
	})
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to mark attendance")
		return
	}

	if err := qtx.AutoLiftHeroBan(ctx, pgtype.UUID{Bytes: att.ID, Valid: true}); err != nil {
		response.InternalServerError(w, r, err, "Failed to auto-lift attendance penalty")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		response.InternalServerError(w, r, err, "Failed to commit attendance update")
		return
	}

	response.Success(w, http.StatusOK, "Attendance marked successfully", toHeroAttendanceResponse(updated))
}
