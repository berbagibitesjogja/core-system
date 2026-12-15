package handler

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/berbagibitesjogja/core-system/internal/dbgen"
	"github.com/berbagibitesjogja/core-system/internal/response"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (h *DonationHandler) PublishDonationHandler(w http.ResponseWriter, r *http.Request) {
	donationIDStr := r.PathValue("id")
	donationUUID, err := uuid.Parse(donationIDStr)
	if err != nil {
		response.BadRequest(w, r, "VAL_001", "Invalid donation ID format", nil)
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to start database transaction")
		return
	}
	defer tx.Rollback(r.Context())

	txQueries := h.queries.WithTx(tx)
	donation, err := txQueries.GetDonationByIDForUpdate(r.Context(), donationUUID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.NotFound(w, r, "Donation not found")
			return
		}
		response.InternalServerError(w, r, err, "Failed to retrieve donation")
		return
	}

	if donation.Status != dbgen.DonationStatusDraft {
		response.BadRequest(w, r, "VAL_001", "Only draft donations can be published", map[string]string{
			"status": fmt.Sprintf("Current status is %s", donation.Status),
		})
		return
	}

	sponsorActive, err := txQueries.SponsorExists(r.Context(), donation.SponsorID)
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to verify sponsor")
		return
	}
	if !sponsorActive {
		response.BadRequest(w, r, "VAL_002", "Sponsor has been deleted", map[string]string{
			"sponsor_id": "Sponsor has been deleted",
		})
		return
	}

	if donation.Quota <= 0 {
		response.BadRequest(w, r, "VAL_001", "Donation quota must be greater than 0", nil)
		return
	}

	if !donation.EventAt.After(time.Now()) {
		response.BadRequest(w, r, "VAL_001", "Distribution event must be in the future to publish", map[string]string{
			"event_at": "Must be a future time",
		})
		return
	}

	foods, err := txQueries.ListFoodsByDonationID(r.Context(), donationUUID)
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to check donation food items")
		return
	}
	if len(foods) == 0 {
		response.BadRequest(w, r, "VAL_001", "Cannot publish donation without food items", map[string]string{
			"foods": "At least one food item is required",
		})
		return
	}

	targets, err := txQueries.ListTargetsByDonationID(r.Context(), donationUUID)
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to check donation targets")
		return
	}
	if len(targets) > 0 && donation.HeroQuota > 0 {
		hasHeroVariant := false
		for _, t := range targets {
			if t.CategoryVariant == "university" || t.CategoryVariant == "kipk" {
				hasHeroVariant = true
				break
			}
		}
		if !hasHeroVariant {
			response.BadRequest(w, r, "VAL_001", "Validation failed", map[string]string{
				"hero_quota": "Hero quota must be 0 when only organization categories are targeted",
			})
			return
		}
	}

	targetStatus := dbgen.DonationStatusOpen

	if _, err := txQueries.UpdateDonationStatus(r.Context(), dbgen.UpdateDonationStatusParams{
		ID:     donationUUID,
		Status: targetStatus,
	}); err != nil {
		response.InternalServerError(w, r, err, "Failed to publish donation")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		response.InternalServerError(w, r, err, "Failed to commit donation publish")
		return
	}

	staffResp, err := h.getDonationStaffResponse(r.Context(), donationUUID)
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to retrieve donation details")
		return
	}

	response.Success(w, http.StatusOK, "Donation published successfully", staffResp)
}

func (h *DonationHandler) CloseDonationHandler(w http.ResponseWriter, r *http.Request) {
	donationIDStr := r.PathValue("id")
	donationUUID, err := uuid.Parse(donationIDStr)
	if err != nil {
		response.BadRequest(w, r, "VAL_001", "Invalid donation ID format", nil)
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to start database transaction")
		return
	}
	defer tx.Rollback(r.Context())

	txQueries := h.queries.WithTx(tx)
	donation, err := txQueries.GetDonationByIDForUpdate(r.Context(), donationUUID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.NotFound(w, r, "Donation not found")
			return
		}
		response.InternalServerError(w, r, err, "Failed to retrieve donation")
		return
	}

	if donation.Status == dbgen.DonationStatusClosed {
		response.BadRequest(w, r, "VAL_001", "Donation is already closed", nil)
		return
	}

	if donation.Status != dbgen.DonationStatusOpen {
		response.BadRequest(w, r, "VAL_001", "Only open donations can be manually closed", map[string]string{
			"status": fmt.Sprintf("Current status is %s", donation.Status),
		})
		return
	}

	if _, err := txQueries.UpdateDonationStatus(r.Context(), dbgen.UpdateDonationStatusParams{
		ID:     donationUUID,
		Status: dbgen.DonationStatusClosed,
	}); err != nil {
		response.InternalServerError(w, r, err, "Failed to close donation")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		response.InternalServerError(w, r, err, "Failed to commit donation close")
		return
	}

	staffResp, err := h.getDonationStaffResponse(r.Context(), donationUUID)
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to retrieve donation details")
		return
	}

	response.Success(w, http.StatusOK, "Donation closed successfully", staffResp)
}

func (h *DonationHandler) ReopenDonationHandler(w http.ResponseWriter, r *http.Request) {
	donationIDStr := r.PathValue("id")
	donationUUID, err := uuid.Parse(donationIDStr)
	if err != nil {
		response.BadRequest(w, r, "VAL_001", "Invalid donation ID format", nil)
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to start database transaction")
		return
	}
	defer tx.Rollback(r.Context())

	txQueries := h.queries.WithTx(tx)
	donation, err := txQueries.GetDonationByIDForUpdate(r.Context(), donationUUID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.NotFound(w, r, "Donation not found")
			return
		}
		response.InternalServerError(w, r, err, "Failed to retrieve donation")
		return
	}

	if donation.Status == dbgen.DonationStatusOpen {
		response.BadRequest(w, r, "VAL_001", "Donation is already open", nil)
		return
	}

	if donation.Status != dbgen.DonationStatusClosed {
		response.BadRequest(w, r, "VAL_001", "Only closed donations can be reopened", map[string]string{
			"status": fmt.Sprintf("Current status is %s", donation.Status),
		})
		return
	}

	if donation.HeroQuota > 0 && donation.Remain <= 0 {
		response.BadRequest(w, r, "VAL_001", "Cannot reopen donation with zero remaining quota", map[string]string{
			"remain": "Hero quota must be increased before reopening",
		})
		return
	}

	if !donation.EventAt.After(time.Now()) {
		response.BadRequest(w, r, "VAL_001", "Cannot reopen past donation event", map[string]string{
			"event_at": "Distribution event time has already passed",
		})
		return
	}

	if _, err := txQueries.UpdateDonationStatus(r.Context(), dbgen.UpdateDonationStatusParams{
		ID:     donationUUID,
		Status: dbgen.DonationStatusOpen,
	}); err != nil {
		response.InternalServerError(w, r, err, "Failed to reopen donation")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		response.InternalServerError(w, r, err, "Failed to commit donation reopen")
		return
	}

	staffResp, err := h.getDonationStaffResponse(r.Context(), donationUUID)
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to retrieve donation details")
		return
	}

	response.Success(w, http.StatusOK, "Donation reopened successfully", staffResp)
}

func (h *DonationHandler) CompleteDonationHandler(w http.ResponseWriter, r *http.Request) {
	donationIDStr := r.PathValue("id")
	donationUUID, err := uuid.Parse(donationIDStr)
	if err != nil {
		response.BadRequest(w, r, "VAL_001", "Invalid donation ID format", nil)
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to start database transaction")
		return
	}
	defer tx.Rollback(r.Context())

	txQueries := h.queries.WithTx(tx)
	donation, err := txQueries.GetDonationByIDForUpdate(r.Context(), donationUUID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.NotFound(w, r, "Donation not found")
			return
		}
		response.InternalServerError(w, r, err, "Failed to retrieve donation")
		return
	}

	if donation.Status == dbgen.DonationStatusCompleted {
		response.BadRequest(w, r, "VAL_001", "Donation is already completed", nil)
		return
	}

	if donation.Status != dbgen.DonationStatusOpen && donation.Status != dbgen.DonationStatusClosed {
		response.BadRequest(w, r, "VAL_001", "Only open or closed donations can be completed", map[string]string{
			"status": fmt.Sprintf("Current status is %s", donation.Status),
		})
		return
	}

	if _, err := txQueries.UpdateDonationStatus(r.Context(), dbgen.UpdateDonationStatusParams{
		ID:     donationUUID,
		Status: dbgen.DonationStatusCompleted,
	}); err != nil {
		response.InternalServerError(w, r, err, "Failed to complete donation")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		response.InternalServerError(w, r, err, "Failed to commit donation completion")
		return
	}

	staffResp, err := h.getDonationStaffResponse(r.Context(), donationUUID)
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to retrieve donation details")
		return
	}

	response.Success(w, http.StatusOK, "Donation marked as completed", staffResp)
}

func (h *DonationHandler) CancelDonationHandler(w http.ResponseWriter, r *http.Request) {
	donationIDStr := r.PathValue("id")
	donationUUID, err := uuid.Parse(donationIDStr)
	if err != nil {
		response.BadRequest(w, r, "VAL_001", "Invalid donation ID format", nil)
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to start database transaction")
		return
	}
	defer tx.Rollback(r.Context())

	txQueries := h.queries.WithTx(tx)
	donation, err := txQueries.GetDonationByIDForUpdate(r.Context(), donationUUID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.NotFound(w, r, "Donation not found")
			return
		}
		response.InternalServerError(w, r, err, "Failed to retrieve donation")
		return
	}

	if donation.Status == dbgen.DonationStatusCancelled {
		response.BadRequest(w, r, "VAL_001", "Donation is already cancelled", nil)
		return
	}

	if donation.Status == dbgen.DonationStatusCompleted {
		response.BadRequest(w, r, "VAL_001", "Cannot cancel completed donation", map[string]string{
			"status": "Current status is completed",
		})
		return
	}

	if _, err := txQueries.UpdateDonationStatus(r.Context(), dbgen.UpdateDonationStatusParams{
		ID:     donationUUID,
		Status: dbgen.DonationStatusCancelled,
	}); err != nil {
		response.InternalServerError(w, r, err, "Failed to cancel donation")
		return
	}

	err = txQueries.AutoLiftSystemBansByDonation(r.Context(), pgtype.UUID{Bytes: donationUUID, Valid: true})
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to auto-lift user bans for cancelled donation")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		response.InternalServerError(w, r, err, "Failed to commit donation cancellation")
		return
	}

	staffResp, err := h.getDonationStaffResponse(r.Context(), donationUUID)
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to retrieve donation details")
		return
	}

	response.Success(w, http.StatusOK, "Donation cancelled successfully", staffResp)
}
