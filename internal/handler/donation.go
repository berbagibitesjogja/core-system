package handler

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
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

type DonationHandler struct {
	pool    *pgxpool.Pool
	cfg     *config.Config
	queries *dbgen.Queries
}

func NewDonationHandler(pool *pgxpool.Pool, cfg *config.Config) *DonationHandler {
	return &DonationHandler{
		pool:    pool,
		cfg:     cfg,
		queries: dbgen.New(pool),
	}
}

func (h *DonationHandler) CreateDonationHandler(w http.ResponseWriter, r *http.Request) {
	var req CreateDonationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.BadRequest(w, r, "VAL_001", "Invalid request body", nil)
		return
	}

	sponsorUUID, eventTime, quota, heroQuota, hideFromPublic, hideSponsor, fieldErrors := ValidateCreateDonationRequest(req)
	if len(fieldErrors) > 0 {
		response.BadRequest(w, r, "VAL_001", "Validation failed", fieldErrors)
		return
	}

	claims, ok := middleware.GetClaims(r.Context())
	if !ok || claims == nil {
		response.Unauthorized(w, r, "Authentication required")
		return
	}

	sponsorActive, err := h.queries.SponsorExists(r.Context(), sponsorUUID)
	if err != nil || !sponsorActive {
		response.BadRequest(w, r, "VAL_002", "Validation failed", map[string]string{
			"sponsor_id": "Referenced sponsor does not exist or has been deleted",
		})
		return
	}

	foodItemIDs := make([]int32, 0, len(req.Foods))
	for _, f := range req.Foods {
		foodItemIDs = append(foodItemIDs, f.FoodItemID)
	}
	foodCount, err := h.queries.CountFoodItemsByIDs(r.Context(), foodItemIDs)
	if err != nil || int(foodCount) != len(foodItemIDs) {
		response.BadRequest(w, r, "VAL_002", "Validation failed", map[string]string{
			"foods": "One or more referenced food items do not exist",
		})
		return
	}

	targetUUIDs := make([]uuid.UUID, 0, len(req.BeneficiaryCategoryIDs))
	for _, tStr := range req.BeneficiaryCategoryIDs {
		u, _ := uuid.Parse(strings.TrimSpace(tStr))
		targetUUIDs = append(targetUUIDs, u)
	}

	hasHeroVariant := false
	if len(targetUUIDs) > 0 {
		cats, err := h.queries.ListBeneficiaryCategoryVariantsByIDs(r.Context(), targetUUIDs)
		if err != nil {
			response.InternalServerError(w, r, err, "Failed to verify beneficiary categories")
			return
		}

		for _, cat := range cats {
			if cat.Variant == "university" || cat.Variant == "kipk" {
				hasHeroVariant = true
			}
		}

		if len(cats) != len(targetUUIDs) {
			response.BadRequest(w, r, "VAL_002", "Validation failed", map[string]string{
				"beneficiary_category_ids": "One or more referenced beneficiary categories do not exist or have been deleted",
			})
			return
		}

		if !hasHeroVariant && heroQuota > 0 {
			response.BadRequest(w, r, "VAL_001", "Validation failed", map[string]string{
				"hero_quota": "Hero quota must be 0 when only organization categories are targeted",
			})
			return
		}
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to start database transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()
	txQueries := h.queries.WithTx(tx)

	var addrParam, mapsParam, msgParam pgtype.Text
	if req.Address != nil && strings.TrimSpace(*req.Address) != "" {
		addrParam = pgtype.Text{String: strings.TrimSpace(*req.Address), Valid: true}
	}
	if req.Maps != nil && strings.TrimSpace(*req.Maps) != "" {
		mapsParam = pgtype.Text{String: strings.TrimSpace(*req.Maps), Valid: true}
	}
	if req.Message != nil && strings.TrimSpace(*req.Message) != "" {
		msgParam = pgtype.Text{String: strings.TrimSpace(*req.Message), Valid: true}
	}

	programParam := dbgen.DonationProgramFoodRescue
	if req.Program != nil {
		p, ok := validDonationPrograms[strings.TrimSpace(*req.Program)]
		if !ok {
			response.BadRequest(w, r, "VAL_001", "Validation failed", map[string]string{
				"program": "Program must be 'Food Rescue' or 'CSR'",
			})
			return
		}
		programParam = p
	}

	var docURLParam pgtype.Text
	if req.DocumentationURL != nil && strings.TrimSpace(*req.DocumentationURL) != "" {
		trimmed := strings.TrimSpace(*req.DocumentationURL)
		if len(trimmed) > 1000 {
			response.BadRequest(w, r, "VAL_001", "Validation failed", map[string]string{
				"documentation_url": "Documentation URL cannot exceed 1000 characters",
			})
			return
		}
		docURLParam = pgtype.Text{String: trimmed, Valid: true}
	}

	enableQrCheckin := true
	if req.EnableQrCheckin != nil {
		enableQrCheckin = *req.EnableQrCheckin
	}

	donation, err := txQueries.CreateDonation(r.Context(), dbgen.CreateDonationParams{
		SponsorID:        sponsorUUID,
		CreatedBy:        pgtype.UUID{Bytes: claims.UserID, Valid: true},
		EventAt:          eventTime,
		Quota:            quota,
		HeroQuota:        heroQuota,
		Remain:           heroQuota,
		Address:          addrParam,
		Maps:             mapsParam,
		Message:          msgParam,
		Status:           dbgen.DonationStatusDraft,
		HideFromPublic:   hideFromPublic,
		HideSponsor:      hideSponsor,
		Program:          programParam,
		DocumentationUrl: docURLParam,
		EnableQrCheckin:  enableQrCheckin,
		QrToken:          pgtype.Text{String: generateQRToken(), Valid: true},
	})
	if err != nil {
		if response.HandleDBError(w, r, err) {
			return
		}
		response.InternalServerError(w, r, err, "Failed to create donation record")
		return
	}

	for _, f := range req.Foods {
		num, err := Float64ToNumeric(f.Quantity)
		if err != nil {
			response.BadRequest(w, r, "VAL_001", "Validation failed", map[string]string{
				"foods": "Invalid food quantity numeric format",
			})
			return
		}
		unitClean := strings.ToLower(strings.TrimSpace(f.Unit))
		isSpoiled := false
		if f.IsSpoiled != nil {
			isSpoiled = *f.IsSpoiled
		}
		var foodNotes pgtype.Text
		if f.Notes != nil && strings.TrimSpace(*f.Notes) != "" {
			foodNotes = pgtype.Text{String: strings.TrimSpace(*f.Notes), Valid: true}
		}
		_, err = txQueries.CreateFood(r.Context(), dbgen.CreateFoodParams{
			DonationID: donation.ID,
			FoodItemID: f.FoodItemID,
			Quantity:   num,
			Unit:       validFoodUnits[unitClean],
			IsSpoiled:  isSpoiled,
			Notes:      foodNotes,
		})
		if err != nil {
			if response.HandleDBError(w, r, err) {
				return
			}
			response.InternalServerError(w, r, err, "Failed to attach food item to donation")
			return
		}
	}

	for _, catUUID := range targetUUIDs {
		_, err = txQueries.CreateDonationTarget(r.Context(), dbgen.CreateDonationTargetParams{
			DonationID:            donation.ID,
			BeneficiaryCategoryID: catUUID,
		})
		if err != nil {
			if response.HandleDBError(w, r, err) {
				return
			}
			response.InternalServerError(w, r, err, "Failed to attach target category to donation")
			return
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		response.InternalServerError(w, r, err, "Failed to commit donation creation")
		return
	}

	staffResp, err := h.getDonationStaffResponse(r.Context(), donation.ID)
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to retrieve created donation details")
		return
	}
	response.Success(w, http.StatusCreated, "Donation created successfully", staffResp)
}

func (h *DonationHandler) GetDonationByIDHandler(w http.ResponseWriter, r *http.Request) {
	idParam := strings.TrimSpace(r.PathValue("id"))
	donationUUID, err := uuid.Parse(idParam)
	if err != nil {
		response.BadRequest(w, r, "VAL_001", "Invalid donation ID format", nil)
		return
	}

	details, err := h.queries.GetDonationDetailsByID(r.Context(), donationUUID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.NotFound(w, r, "Donation not found")
			return
		}
		response.InternalServerError(w, r, err, "Failed to retrieve donation details")
		return
	}

	claims, ok := middleware.GetClaims(r.Context())
	isStaff := ok && claims != nil && claims.IsStaff

	if !isStaff {

		if details.HideFromPublic {
			response.NotFound(w, r, "Donation not found")
			return
		}

		if details.Status == dbgen.DonationStatusDraft || details.Status == dbgen.DonationStatusCancelled {
			response.NotFound(w, r, "Donation not found")
			return
		}

		if details.Status == dbgen.DonationStatusCompleted {
			cutoff := time.Now().Add(-h.cfg.Donation.PastDaysWindow)
			if details.EventAt.Before(cutoff) {
				response.NotFound(w, r, "Donation not found")
				return
			}
		}
	}

	foodsList, err := h.queries.ListFoodsByDonationID(r.Context(), donationUUID)
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to retrieve donation food items")
		return
	}
	foodResponses := buildFoodResponses(foodsList)

	targetsList, err := h.queries.ListTargetsByDonationID(r.Context(), donationUUID)
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to retrieve donation target categories")
		return
	}
	targetResponses := buildTargetResponses(targetsList, isStaff)

	if isStaff {
		staffResp := buildDonationStaffResponse(details, foodResponses, targetResponses)
		response.Success(w, http.StatusOK, "Donation retrieved successfully", staffResp)
		return
	}

	publicResp := buildDonationPublicResponse(details, foodResponses, targetResponses)
	response.Success(w, http.StatusOK, "Donation retrieved successfully", publicResp)
}

func (h *DonationHandler) UpdateDonationHandler(w http.ResponseWriter, r *http.Request) {
	idParam := strings.TrimSpace(r.PathValue("id"))
	donationUUID, err := uuid.Parse(idParam)
	if err != nil {
		response.BadRequest(w, r, "VAL_001", "Invalid donation ID format", nil)
		return
	}

	var req UpdateDonationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.BadRequest(w, r, "VAL_001", "Invalid request body", nil)
		return
	}

	sponsorUUID, eventTime, fieldErrors := ValidateUpdateDonationRequest(req)
	if len(fieldErrors) > 0 {
		response.BadRequest(w, r, "VAL_001", "Validation failed", fieldErrors)
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to start database transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()
	txQueries := h.queries.WithTx(tx)

	current, err := txQueries.GetDonationByIDForUpdate(r.Context(), donationUUID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.NotFound(w, r, "Donation not found")
			return
		}
		response.InternalServerError(w, r, err, "Failed to retrieve donation")
		return
	}

	if current.Status == dbgen.DonationStatusCompleted || current.Status == dbgen.DonationStatusCancelled {
		response.BadRequest(w, r, "VAL_001", "Cannot edit completed or cancelled donation", nil)
		return
	}

	finalQuota := current.Quota
	if req.Quota != nil {
		finalQuota = int32(*req.Quota)
	}

	finalHeroQuota := current.HeroQuota
	finalRemain := current.Remain
	if req.HeroQuota != nil {
		newHero := int32(*req.HeroQuota)
		if newHero < 0 {
			response.BadRequest(w, r, "VAL_001", "Validation failed", map[string]string{
				"hero_quota": "Hero quota cannot be negative",
			})
			return
		}

		activeClaims, err := txQueries.CountActiveHeroClaimsByDonation(r.Context(), donationUUID)
		if err != nil {
			response.InternalServerError(w, r, err, "Failed to count active hero claims")
			return
		}

		if newHero < activeClaims {
			response.Conflict(w, r, "QUOTA_BELOW_ACTIVE_CLAIMS", fmt.Sprintf("New hero quota (%d) cannot be less than active reservations (%d)", newHero, activeClaims))
			return
		}

		finalHeroQuota = newHero
		finalRemain = newHero - activeClaims
	}

	if finalHeroQuota > finalQuota {
		response.BadRequest(w, r, "VAL_001", "Validation failed", map[string]string{
			"hero_quota": "Hero quota cannot exceed total quota",
		})
		return
	}

	finalEventAt := current.EventAt
	if eventTime != nil {
		finalEventAt = *eventTime
	}

	if eventTime != nil && current.Status == dbgen.DonationStatusOpen && !finalEventAt.After(time.Now()) {
		response.BadRequest(w, r, "VAL_001", "Validation failed", map[string]string{
			"event_at": "Distribution event cannot be in the past for an open donation",
		})
		return
	}

	finalStatus := current.Status

	finalSponsorID := current.SponsorID
	if sponsorUUID != nil {
		sponsorActive, err := txQueries.SponsorExists(r.Context(), *sponsorUUID)
		if err != nil || !sponsorActive {
			response.BadRequest(w, r, "VAL_002", "Validation failed", map[string]string{
				"sponsor_id": "Referenced sponsor does not exist or has been deleted",
			})
			return
		}
		finalSponsorID = *sponsorUUID
	}

	finalAddress := current.Address
	if req.Address != nil {
		addrClean := strings.TrimSpace(*req.Address)
		finalAddress = pgtype.Text{String: addrClean, Valid: addrClean != ""}
	}

	finalMaps := current.Maps
	if req.Maps != nil {
		mapsClean := strings.TrimSpace(*req.Maps)
		finalMaps = pgtype.Text{String: mapsClean, Valid: mapsClean != ""}
	}

	finalMessage := current.Message
	if req.Message != nil {
		msgClean := strings.TrimSpace(*req.Message)
		finalMessage = pgtype.Text{String: msgClean, Valid: msgClean != ""}
	}

	finalHideFromPublic := current.HideFromPublic
	if req.HideFromPublic != nil {
		finalHideFromPublic = *req.HideFromPublic
	}

	finalHideSponsor := current.HideSponsor
	if req.HideSponsor != nil {
		finalHideSponsor = *req.HideSponsor
	}

	if req.BeneficiaryCategoryIDs != nil {
		targetUUIDs := make([]uuid.UUID, 0, len(req.BeneficiaryCategoryIDs))
		for _, tStr := range req.BeneficiaryCategoryIDs {
			u, _ := uuid.Parse(strings.TrimSpace(tStr))
			targetUUIDs = append(targetUUIDs, u)
		}

		hasHeroVariant := false
		if len(targetUUIDs) > 0 {
			cats, err := txQueries.ListBeneficiaryCategoryVariantsByIDs(r.Context(), targetUUIDs)
			if err != nil {
				response.InternalServerError(w, r, err, "Failed to verify beneficiary categories")
				return
			}

			for _, cat := range cats {
				if cat.Variant == "university" || cat.Variant == "kipk" {
					hasHeroVariant = true
				}
			}

			if len(cats) != len(targetUUIDs) {
				response.BadRequest(w, r, "VAL_002", "Validation failed", map[string]string{
					"beneficiary_category_ids": "One or more referenced beneficiary categories do not exist or have been deleted",
				})
				return
			}

			if !hasHeroVariant && finalHeroQuota > 0 {
				response.BadRequest(w, r, "VAL_001", "Validation failed", map[string]string{
					"hero_quota": "Hero quota must be 0 when only organization categories are targeted",
				})
				return
			}
		}

		if err := txQueries.DeleteTargetsByDonationID(r.Context(), donationUUID); err != nil {
			response.InternalServerError(w, r, err, "Failed to update target categories")
			return
		}

		for _, tid := range targetUUIDs {
			if _, err := txQueries.CreateDonationTarget(r.Context(), dbgen.CreateDonationTargetParams{
				DonationID:            donationUUID,
				BeneficiaryCategoryID: tid,
			}); err != nil {
				response.InternalServerError(w, r, err, "Failed to attach target category")
				return
			}
		}
	} else if req.HeroQuota != nil && finalHeroQuota > 0 {

		existingTargets, err := txQueries.ListTargetsByDonationID(r.Context(), donationUUID)
		if err == nil && len(existingTargets) > 0 {
			hasHeroVariant := false
			for _, et := range existingTargets {
				if et.CategoryVariant == "university" || et.CategoryVariant == "kipk" {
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
	}

	if req.Foods != nil {
		foodItemIDs := make([]int32, 0, len(req.Foods))
		for _, f := range req.Foods {
			foodItemIDs = append(foodItemIDs, f.FoodItemID)
		}
		foodCount, err := txQueries.CountFoodItemsByIDs(r.Context(), foodItemIDs)
		if err != nil || int(foodCount) != len(foodItemIDs) {
			response.BadRequest(w, r, "VAL_002", "Validation failed", map[string]string{
				"foods": "One or more referenced food items do not exist",
			})
			return
		}

		if err := txQueries.DeleteFoodsByDonationID(r.Context(), donationUUID); err != nil {
			response.InternalServerError(w, r, err, "Failed to update food items")
			return
		}

		for _, f := range req.Foods {
			qtyNumeric, err := Float64ToNumeric(f.Quantity)
			if err != nil {
				response.BadRequest(w, r, "VAL_001", "Invalid food quantity", nil)
				return
			}
			unitClean := dbgen.FoodUnit(strings.ToLower(strings.TrimSpace(f.Unit)))
			isSpoiled := false
			if f.IsSpoiled != nil {
				isSpoiled = *f.IsSpoiled
			}
			var foodNotes pgtype.Text
			if f.Notes != nil && strings.TrimSpace(*f.Notes) != "" {
				foodNotes = pgtype.Text{String: strings.TrimSpace(*f.Notes), Valid: true}
			}
			if _, err := txQueries.CreateFood(r.Context(), dbgen.CreateFoodParams{
				DonationID: donationUUID,
				FoodItemID: f.FoodItemID,
				Quantity:   qtyNumeric,
				Unit:       unitClean,
				IsSpoiled:  isSpoiled,
				Notes:      foodNotes,
			}); err != nil {
				response.InternalServerError(w, r, err, "Failed to attach food item")
				return
			}
		}
	}

	finalProgram := current.Program
	if req.Program != nil {
		p, ok := validDonationPrograms[strings.TrimSpace(*req.Program)]
		if !ok {
			response.BadRequest(w, r, "VAL_001", "Validation failed", map[string]string{
				"program": "Program must be 'Food Rescue' or 'CSR'",
			})
			return
		}
		finalProgram = p
	}

	finalDocURL := current.DocumentationUrl
	if req.DocumentationURL != nil {
		trimmed := strings.TrimSpace(*req.DocumentationURL)
		if trimmed == "" {
			finalDocURL = pgtype.Text{Valid: false}
		} else if len(trimmed) > 1000 {
			response.BadRequest(w, r, "VAL_001", "Validation failed", map[string]string{
				"documentation_url": "Documentation URL cannot exceed 1000 characters",
			})
			return
		} else {
			finalDocURL = pgtype.Text{String: trimmed, Valid: true}
		}
	}

	finalEnableQrCheckin := current.EnableQrCheckin
	if req.EnableQrCheckin != nil {
		finalEnableQrCheckin = *req.EnableQrCheckin
	}

	_, err = txQueries.UpdateDonation(r.Context(), dbgen.UpdateDonationParams{
		ID:               donationUUID,
		SponsorID:        finalSponsorID,
		EventAt:          finalEventAt,
		Quota:            finalQuota,
		HeroQuota:        finalHeroQuota,
		Remain:           finalRemain,
		Address:          finalAddress,
		Maps:             finalMaps,
		Message:          finalMessage,
		Status:           finalStatus,
		HideFromPublic:   finalHideFromPublic,
		HideSponsor:      finalHideSponsor,
		Program:          finalProgram,
		DocumentationUrl: finalDocURL,
		EnableQrCheckin:  finalEnableQrCheckin,
	})
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to update donation")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		response.InternalServerError(w, r, err, "Failed to commit transaction")
		return
	}

	staffResp, err := h.getDonationStaffResponse(r.Context(), donationUUID)
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to retrieve updated donation details")
		return
	}
	response.Success(w, http.StatusOK, "Donation updated successfully", staffResp)
}

func (h *DonationHandler) getDonationStaffResponse(ctx context.Context, donationID uuid.UUID) (*DonationStaffResponse, error) {
	details, err := h.queries.GetDonationDetailsByID(ctx, donationID)
	if err != nil {
		return nil, err
	}

	foodsList, err := h.queries.ListFoodsByDonationID(ctx, donationID)
	if err != nil {
		return nil, err
	}
	foodResponses := buildFoodResponses(foodsList)

	targetsList, err := h.queries.ListTargetsByDonationID(ctx, donationID)
	if err != nil {
		return nil, err
	}
	targetResponses := buildTargetResponses(targetsList, true)

	staffResp := buildDonationStaffResponse(details, foodResponses, targetResponses)
	return &staffResp, nil
}

func (h *DonationHandler) DeleteDonationHandler(w http.ResponseWriter, r *http.Request) {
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
		response.BadRequest(w, r, "VAL_001", "Only draft donations can be deleted; non-draft donations must be cancelled instead", map[string]string{
			"status": fmt.Sprintf("Current status is %s", donation.Status),
		})
		return
	}

	row, err := txQueries.SoftDeleteDonation(r.Context(), donationUUID)
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to delete donation")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		response.InternalServerError(w, r, err, "Failed to commit donation deletion")
		return
	}

	response.Success(w, http.StatusOK, "Donation deleted successfully", map[string]string{
		"id": row.ID.String(),
	})
}

func generateQRToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return uuid.New().String()
	}
	return hex.EncodeToString(b)
}
