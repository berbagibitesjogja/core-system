package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/berbagibitesjogja/core-system/internal/dbgen"
	"github.com/berbagibitesjogja/core-system/internal/middleware"
	"github.com/berbagibitesjogja/core-system/internal/response"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (h *StaffWarHandler) ClaimStaffSlotHandler(w http.ResponseWriter, r *http.Request) {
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

	slotIDStr := r.PathValue("slot_id")
	slotID, err := strconv.ParseInt(slotIDStr, 10, 64)
	if err != nil {
		response.BadRequest(w, r, "VAL_002", "Invalid slot ID", nil)
		return
	}

	staffProfile, err := h.queries.GetStaffByUserID(ctx, claims.UserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.Forbidden(w, r, "Staff profile not found")
			return
		}
		response.InternalServerError(w, r, err, "Failed to query staff division")
		return
	}
	staffDivisionID := staffProfile.DivisionID

	bans, err := h.queries.GetActiveStaffBans(ctx, claims.UserID)
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to evaluate staff ban status")
		return
	}
	for _, ban := range bans {
		count, err := h.queries.CountCompletedEligibleDonationsForStaff(ctx, dbgen.CountCompletedEligibleDonationsForStaffParams{
			StaffID:    claims.UserID,
			DivisionID: staffDivisionID,
			BaselineAt: ban.BaselineAt,
		})
		if err != nil {
			response.InternalServerError(w, r, err, "Failed to evaluate completed staff events for ban")
			return
		}
		if count < ban.DonationCount {
			response.ForbiddenWithCode(w, r, "WAR_002", "Account is temporarily suspended from staff shifts")
			return
		}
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
		response.InternalServerError(w, r, err, "Failed to query donation")
		return
	}

	if don.Status != dbgen.DonationStatusOpen || !don.EventAt.After(time.Now()) {
		response.BadRequest(w, r, "VAL_002", "Donation event is not open for shift claims", nil)
		return
	}

	slot, err := qtx.GetWarSlotByIDForUpdate(ctx, slotID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.NotFound(w, r, "War slot not found for this donation")
			return
		}
		response.InternalServerError(w, r, err, "Failed to query war slot")
		return
	}
	if slot.DonationID != donationID {
		response.NotFound(w, r, "War slot not found for this donation")
		return
	}

	if slot.DivisionID != staffDivisionID {
		response.Forbidden(w, r, "You can only claim shifts for your own division")
		return
	}

	if slot.Remain <= 0 {
		response.Conflict(w, r, "WAR_001", "No shift slots remaining for this division")
		return
	}

	_, err = qtx.GetActiveStaffAttendance(ctx, dbgen.GetActiveStaffAttendanceParams{
		WarSlotID: slotID,
		StaffID:   claims.UserID,
	})
	if err == nil {
		response.Conflict(w, r, "ALREADY_CLAIMED", "You already have an active shift claim for this slot")
		return
	} else if !errors.Is(err, pgx.ErrNoRows) {
		response.InternalServerError(w, r, err, "Failed to check existing shift claim")
		return
	}

	_, err = qtx.DecrementWarSlotRemain(ctx, slotID)
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to decrement slot quota")
		return
	}

	attendance, err := qtx.CreateStaffAttendance(ctx, dbgen.CreateStaffAttendanceParams{
		WarSlotID: slotID,
		StaffID:   claims.UserID,
	})
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to create staff shift attendance")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		response.InternalServerError(w, r, err, "Failed to commit shift claim")
		return
	}

	response.Success(w, http.StatusCreated, "Shift claimed successfully", toStaffAttendanceResponse(attendance))
}

func (h *StaffWarHandler) CancelStaffSlotHandler(w http.ResponseWriter, r *http.Request) {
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

	slotIDStr := r.PathValue("slot_id")
	slotID, err := strconv.ParseInt(slotIDStr, 10, 64)
	if err != nil {
		response.BadRequest(w, r, "VAL_002", "Invalid slot ID", nil)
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
		response.InternalServerError(w, r, err, "Failed to lock donation")
		return
	}

	now := time.Now()

	if !don.EventAt.After(now) {
		response.BadRequest(w, r, "VAL_002", "Cannot cancel shift reservation after distribution event has started", nil)
		return
	}

	slot, err := qtx.GetWarSlotByIDForUpdate(ctx, slotID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.NotFound(w, r, "War slot not found for this donation")
			return
		}
		response.InternalServerError(w, r, err, "Failed to lock war slot")
		return
	}
	if slot.DonationID != donationID {
		response.NotFound(w, r, "War slot not found for this donation")
		return
	}

	att, err := qtx.GetActiveStaffAttendanceForUpdate(ctx, dbgen.GetActiveStaffAttendanceForUpdateParams{
		WarSlotID: slotID,
		StaffID:   claims.UserID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.NotFound(w, r, "Active shift reservation not found")
			return
		}
		response.InternalServerError(w, r, err, "Failed to lock shift reservation")
		return
	}

	if att.Status == dbgen.AttendanceStatusAttended {
		response.BadRequest(w, r, "VAL_002", "Cannot cancel shift reservation after attendance has been recorded", nil)
		return
	}
	if att.Status != dbgen.AttendanceStatusRegistered {
		response.BadRequest(w, r, "VAL_002", "Only registered shift reservations can be cancelled", nil)
		return
	}

	isLate := false
	if don.Status != dbgen.DonationStatusCancelled {
		if now.After(don.EventAt.Add(-h.cfg.War.LateCancellationWindow)) {
			hadPriorCancel, err := qtx.HasPriorCancelledStaffAttendance(ctx, dbgen.HasPriorCancelledStaffAttendanceParams{
				DonationID: donationID,
				StaffID:    claims.UserID,
			})
			if err != nil {
				response.InternalServerError(w, r, err, "Failed to check prior cancellation history")
				return
			}

			if hadPriorCancel || now.After(att.CreatedAt.Add(h.cfg.War.StaffCancelGracePeriod)) {
				isLate = true
			}
		}
	}

	if isLate {
		_, err = qtx.UpsertStaffBanOnLateCancel(ctx, dbgen.UpsertStaffBanOnLateCancelParams{
			UserID:                  claims.UserID,
			DonationID:              pgtype.UUID{Bytes: donationID, Valid: true},
			DonationCount:           int32(h.cfg.War.StaffBanEventCount),
			SourceStaffAttendanceID: pgtype.Int8{Int64: att.ID, Valid: true},
		})
		if err != nil {
			response.InternalServerError(w, r, err, "Failed to record late cancellation penalty")
			return
		}
	}

	_, err = qtx.CancelStaffAttendance(ctx, dbgen.CancelStaffAttendanceParams{
		ID:            att.ID,
		CancelledLate: isLate,
	})
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to cancel shift reservation")
		return
	}

	_, err = qtx.IncrementWarSlotRemain(ctx, slotID)
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to restore slot quota")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		response.InternalServerError(w, r, err, "Failed to commit shift cancellation")
		return
	}

	response.Success(w, http.StatusOK, "Shift reservation cancelled successfully", map[string]any{
		"cancelled_late": isLate,
	})
}

func (h *StaffWarHandler) StaffSelfCheckInHandler(w http.ResponseWriter, r *http.Request) {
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

	slotIDStr := r.PathValue("slot_id")
	slotID, err := strconv.ParseInt(slotIDStr, 10, 64)
	if err != nil {
		response.BadRequest(w, r, "VAL_002", "Invalid slot ID", nil)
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
		response.InternalServerError(w, r, err, "Failed to verify donation")
		return
	}

	if don.Status == dbgen.DonationStatusDraft || don.Status == dbgen.DonationStatusCancelled {
		response.BadRequest(w, r, "VAL_002", "Self check-in is not allowed for draft or cancelled donations", nil)
		return
	}

	now := time.Now()
	if now.Before(don.EventAt.Add(-h.cfg.War.StaffSelfCheckInBefore)) || now.After(don.EventAt.Add(h.cfg.War.StaffSelfCheckInAfter)) {
		msg := fmt.Sprintf(
			"Self check-in is only allowed between %s before and %s after the event start time",
			formatWindowDuration(h.cfg.War.StaffSelfCheckInBefore),
			formatWindowDuration(h.cfg.War.StaffSelfCheckInAfter),
		)
		response.BadRequest(w, r, "VAL_002", msg, nil)
		return
	}

	slot, err := qtx.GetWarSlotByIDForUpdate(ctx, slotID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.NotFound(w, r, "War slot not found")
			return
		}
		response.InternalServerError(w, r, err, "Failed to lock war slot")
		return
	}
	if slot.DonationID != donationID {
		response.NotFound(w, r, "War slot not found for this donation")
		return
	}

	att, err := qtx.GetLatestStaffAttendanceForCheckInForUpdate(ctx, dbgen.GetLatestStaffAttendanceForCheckInForUpdateParams{
		WarSlotID: slotID,
		StaffID:   claims.UserID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.NotFound(w, r, "Shift reservation not found")
			return
		}
		response.InternalServerError(w, r, err, "Failed to check attendance")
		return
	}

	if att.CancelledAt.Valid {
		response.BadRequest(w, r, "VAL_002", "Cannot self check-in to a cancelled reservation", nil)
		return
	}

	if att.Status == dbgen.AttendanceStatusAttended {
		response.Success(w, http.StatusOK, "Already checked in", map[string]any{
			"status": "attended",
		})
		return
	}

	if att.Status == dbgen.AttendanceStatusAbsent {
		response.BadRequest(w, r, "VAL_002", "Cannot self check-in after being marked absent by coordinator", nil)
		return
	}

	if att.Status != dbgen.AttendanceStatusRegistered {
		response.BadRequest(w, r, "VAL_002", "Self check-in requires registered status", nil)
		return
	}

	updated, err := qtx.StaffSelfCheckIn(ctx, att.ID)
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to record self check-in")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		response.InternalServerError(w, r, err, "Failed to commit self check-in")
		return
	}

	response.Success(w, http.StatusOK, "Self check-in completed successfully", toStaffAttendanceResponse(updated))
}
