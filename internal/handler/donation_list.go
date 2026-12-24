package handler

import (
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/berbagibitesjogja/core-system/internal/dbgen"
	"github.com/berbagibitesjogja/core-system/internal/middleware"
	"github.com/berbagibitesjogja/core-system/internal/response"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func (h *DonationHandler) ListDonationsHandler(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	page := 1
	if p := query.Get("page"); p != "" {
		if pVal, err := strconv.Atoi(p); err == nil && pVal > 0 {
			page = pVal
		}
	}

	defaultLimit := 20
	maxLimit := 100
	if h.cfg != nil {
		if h.cfg.AppConfig.DefaultLimit > 0 {
			defaultLimit = h.cfg.AppConfig.DefaultLimit
		}
		if h.cfg.AppConfig.MaxLimit > 0 {
			maxLimit = h.cfg.AppConfig.MaxLimit
		}
	}
	limit := defaultLimit
	if l := query.Get("limit"); l != "" {
		if lVal, err := strconv.Atoi(l); err == nil && lVal > 0 {
			if lVal > maxLimit {
				limit = maxLimit
			} else {
				limit = lVal
			}
		}
	}

	claims, ok := middleware.GetClaims(r.Context())
	isStaff := ok && claims != nil && claims.IsStaff

	var sponsorIDParam pgtype.UUID
	if sID := strings.TrimSpace(query.Get("sponsor_id")); sID != "" {
		parsedUUID, err := uuid.Parse(sID)
		if err != nil {
			response.BadRequest(w, r, "VAL_001", "Invalid sponsor_id format", map[string]string{
				"sponsor_id": "Must be a valid UUID",
			})
			return
		}
		sponsorIDParam = pgtype.UUID{Bytes: parsedUUID, Valid: true}
	}

	var programParam dbgen.NullDonationProgram
	if prog := strings.TrimSpace(query.Get("program")); prog != "" {
		p, ok := validDonationPrograms[prog]
		if !ok {
			response.BadRequest(w, r, "VAL_001", "Invalid program filter. Must be one of: Food Rescue, CSR", nil)
			return
		}
		programParam = dbgen.NullDonationProgram{DonationProgram: p, Valid: true}
	}

	if isStaff {

		var statusParam dbgen.NullDonationStatus
		if st := strings.TrimSpace(strings.ToLower(query.Get("status"))); st != "" {
			switch st {
			case string(dbgen.DonationStatusDraft):
				statusParam = dbgen.NullDonationStatus{DonationStatus: dbgen.DonationStatusDraft, Valid: true}
			case string(dbgen.DonationStatusOpen):
				statusParam = dbgen.NullDonationStatus{DonationStatus: dbgen.DonationStatusOpen, Valid: true}
			case string(dbgen.DonationStatusClosed):
				statusParam = dbgen.NullDonationStatus{DonationStatus: dbgen.DonationStatusClosed, Valid: true}
			case string(dbgen.DonationStatusCompleted):
				statusParam = dbgen.NullDonationStatus{DonationStatus: dbgen.DonationStatusCompleted, Valid: true}
			case string(dbgen.DonationStatusCancelled):
				statusParam = dbgen.NullDonationStatus{DonationStatus: dbgen.DonationStatusCancelled, Valid: true}
			default:
				response.BadRequest(w, r, "VAL_001", "Invalid status filter. Must be one of: draft, open, closed, completed, cancelled", nil)
				return
			}
		}

		var searchParam pgtype.Text
		if s := strings.TrimSpace(query.Get("search")); s != "" {
			searchParam = pgtype.Text{String: EscapeLikePattern(s), Valid: true}
		}

		total, err := h.queries.CountDonationsStaff(r.Context(), dbgen.CountDonationsStaffParams{
			Status:    statusParam,
			Search:    searchParam,
			SponsorID: sponsorIDParam,
			Program:   programParam,
		})
		if err != nil {
			response.InternalServerError(w, r, err, "Failed to count donations")
			return
		}

		offset := int32((page - 1) * limit)
		donations, err := h.queries.ListDonationsStaff(r.Context(), dbgen.ListDonationsStaffParams{
			Limit:     int32(limit),
			Offset:    offset,
			Status:    statusParam,
			Search:    searchParam,
			SponsorID: sponsorIDParam,
			Program:   programParam,
		})
		if err != nil {
			response.InternalServerError(w, r, err, "Failed to list donations")
			return
		}

		donationIDs := make([]uuid.UUID, 0, len(donations))
		for _, d := range donations {
			donationIDs = append(donationIDs, d.ID)
		}

		foodsMap := make(map[uuid.UUID][]FoodResponse)
		targetsMap := make(map[uuid.UUID][]TargetResponse)

		if len(donationIDs) > 0 {
			allFoods, err := h.queries.ListFoodsByDonationIDs(r.Context(), donationIDs)
			if err != nil {
				response.InternalServerError(w, r, err, "Failed to batch retrieve donation food items")
				return
			}
			for _, f := range allFoods {
				foodsMap[f.DonationID] = append(foodsMap[f.DonationID], FoodResponse{
					FoodItemID: f.FoodItemID,
					Name:       f.FoodName,
					Quantity:   NumericToFloat64(f.Quantity),
					Unit:       string(f.Unit),
					IsSpoiled:  f.IsSpoiled,
					Notes:      textPtr(f.Notes),
				})
			}

			allTargets, err := h.queries.ListTargetsByDonationIDs(r.Context(), donationIDs)
			if err != nil {
				response.InternalServerError(w, r, err, "Failed to batch retrieve donation target categories")
				return
			}
			for _, t := range allTargets {
				catID := t.BeneficiaryCategoryID.String()
				variant := string(t.CategoryVariant)
				targetsMap[t.DonationID] = append(targetsMap[t.DonationID], TargetResponse{
					BeneficiaryCategoryID: &catID,
					Name:                  t.CategoryName,
					Variant:               &variant,
				})
			}
		}

		data := make([]DonationStaffResponse, 0, len(donations))
		for _, d := range donations {
			fList := foodsMap[d.ID]
			if fList == nil {
				fList = []FoodResponse{}
			}
			tList := targetsMap[d.ID]
			if tList == nil {
				tList = []TargetResponse{}
			}

			var createdByResp *CreatedByResponse
			if d.CreatedBy.Valid {
				cID := uuid.UUID(d.CreatedBy.Bytes).String()
				var cEmail *string
				if d.CreatedByEmail.Valid {
					cEmail = &d.CreatedByEmail.String
				}
				createdByResp = &CreatedByResponse{
					ID:    cID,
					Email: cEmail,
				}
			}

			data = append(data, DonationStaffResponse{
				ID:             d.ID.String(),
				EventAt:        d.EventAt.Format(time.RFC3339),
				Quota:          d.Quota,
				HeroQuota:      d.HeroQuota,
				Remain:         d.Remain,
				Address:        textPtr(d.Address),
				Maps:           textPtr(d.Maps),
				Message:        textPtr(d.Message),
				Status:           string(d.Status),
				Program:          string(d.Program),
				DocumentationURL: textPtr(d.DocumentationUrl),
				HideFromPublic:   d.HideFromPublic,
				HideSponsor:      d.HideSponsor,
				EnableQrCheckin:  d.EnableQrCheckin,
				QrToken:          textPtr(d.QrToken),
				CreatedAt:        d.CreatedAt.Format(time.RFC3339),
				UpdatedAt:      d.UpdatedAt.Format(time.RFC3339),
				Sponsor:        BuildStaffSponsorResponse(d.SponsorID, d.SponsorName, d.SponsorLogo, d.SponsorHidden, d.SponsorHideDonations, d.SponsorDeletedAt.Valid, d.SponsorEmail, d.SponsorPhone, d.SponsorAddress),
				CreatedBy:      createdByResp,
				Foods:          fList,
				Targets:        tList,
			})
		}

		totalPages := 0
		if total > 0 {
			totalPages = int(math.Ceil(float64(total) / float64(limit)))
		}
		meta := response.ResponseMeta{
			Page:       page,
			Limit:      limit,
			Total:      int(total),
			TotalPages: totalPages,
		}
		response.PaginatedSuccess(w, http.StatusOK, "Donations retrieved successfully", data, meta)
		return
	}

	st := strings.TrimSpace(strings.ToLower(query.Get("status")))
	if st != "" && st != "open" && st != "completed" {
		response.BadRequest(w, r, "VAL_001", "Public status filter must be 'open' or 'completed'", nil)
		return
	}

	offset := int32((page - 1) * limit)
	var total int64
	var donationIDs []uuid.UUID

	type publicDonationItem struct {
		ID            uuid.UUID
		EventAt       time.Time
		Quota         int32
		HeroQuota     int32
		Remain        int32
		Address       pgtype.Text
		Maps          pgtype.Text
		Message       pgtype.Text
		Status        dbgen.DonationStatus
		HideSponsor   bool
		CreatedAt     time.Time
		UpdatedAt     time.Time
		SponsorID     uuid.UUID
		SponsorName   string
		SponsorLogo   pgtype.UUID
		SponsorHidden bool
	}

	var items []publicDonationItem

	if st == "completed" {
		cutoff := time.Now().Add(-h.cfg.Donation.PastDaysWindow)
		tCount, err := h.queries.CountDonationsPublicPast(r.Context(), dbgen.CountDonationsPublicPastParams{
			EventAt:   cutoff,
			SponsorID: sponsorIDParam,
		})
		if err != nil {
			response.InternalServerError(w, r, err, "Failed to count past donations")
			return
		}
		total = tCount

		pastDonations, err := h.queries.ListDonationsPublicPast(r.Context(), dbgen.ListDonationsPublicPastParams{
			EventAt:   cutoff,
			Limit:     int32(limit),
			Offset:    offset,
			SponsorID: sponsorIDParam,
		})
		if err != nil {
			response.InternalServerError(w, r, err, "Failed to list past donations")
			return
		}

		for _, d := range pastDonations {
			donationIDs = append(donationIDs, d.ID)
			items = append(items, publicDonationItem{
				ID:            d.ID,
				EventAt:       d.EventAt,
				Quota:         d.Quota,
				HeroQuota:     d.HeroQuota,
				Remain:        d.Remain,
				Address:       d.Address,
				Maps:          d.Maps,
				Message:       d.Message,
				Status:        d.Status,
				HideSponsor:   d.HideSponsor,
				CreatedAt:     d.CreatedAt,
				UpdatedAt:     d.UpdatedAt,
				SponsorID:     d.SponsorID,
				SponsorName:   d.SponsorName,
				SponsorLogo:   d.SponsorLogo,
				SponsorHidden: d.SponsorHidden,
			})
		}
	} else {

		tCount, err := h.queries.CountDonationsPublicOpen(r.Context(), dbgen.CountDonationsPublicOpenParams{
			SponsorID: sponsorIDParam,
			Program:   programParam,
		})
		if err != nil {
			response.InternalServerError(w, r, err, "Failed to count active donations")
			return
		}
		total = tCount

		openDonations, err := h.queries.ListDonationsPublicOpen(r.Context(), dbgen.ListDonationsPublicOpenParams{
			Limit:     int32(limit),
			Offset:    offset,
			SponsorID: sponsorIDParam,
			Program:   programParam,
		})
		if err != nil {
			response.InternalServerError(w, r, err, "Failed to list active donations")
			return
		}

		for _, d := range openDonations {
			donationIDs = append(donationIDs, d.ID)
			items = append(items, publicDonationItem{
				ID:            d.ID,
				EventAt:       d.EventAt,
				Quota:         d.Quota,
				HeroQuota:     d.HeroQuota,
				Remain:        d.Remain,
				Address:       d.Address,
				Maps:          d.Maps,
				Message:       d.Message,
				Status:        d.Status,
				HideSponsor:   d.HideSponsor,
				CreatedAt:     d.CreatedAt,
				UpdatedAt:     d.UpdatedAt,
				SponsorID:     d.SponsorID,
				SponsorName:   d.SponsorName,
				SponsorLogo:   d.SponsorLogo,
				SponsorHidden: d.SponsorHidden,
			})
		}
	}

	foodsMap := make(map[uuid.UUID][]FoodResponse)
	targetsMap := make(map[uuid.UUID][]TargetResponse)

	if len(donationIDs) > 0 {
		allFoods, err := h.queries.ListFoodsByDonationIDs(r.Context(), donationIDs)
		if err != nil {
			response.InternalServerError(w, r, err, "Failed to batch retrieve donation food items")
			return
		}
		for _, f := range allFoods {
			foodsMap[f.DonationID] = append(foodsMap[f.DonationID], FoodResponse{
				FoodItemID: f.FoodItemID,
				Name:       f.FoodName,
				Quantity:   NumericToFloat64(f.Quantity),
				Unit:       string(f.Unit),
				IsSpoiled:  f.IsSpoiled,
				Notes:      textPtr(f.Notes),
			})
		}

		allTargets, err := h.queries.ListTargetsByDonationIDs(r.Context(), donationIDs)
		if err != nil {
			response.InternalServerError(w, r, err, "Failed to batch retrieve donation target categories")
			return
		}
		hasHiddenByDonation := make(map[uuid.UUID]bool)
		for _, t := range allTargets {
			if t.CategoryHidden {
				hasHiddenByDonation[t.DonationID] = true
				continue
			}
			catID := t.BeneficiaryCategoryID.String()
			variant := string(t.CategoryVariant)
			targetsMap[t.DonationID] = append(targetsMap[t.DonationID], TargetResponse{
				BeneficiaryCategoryID: &catID,
				Name:                  t.CategoryName,
				Variant:               &variant,
			})
		}
		for donID, hasHidden := range hasHiddenByDonation {
			if hasHidden {
				targetsMap[donID] = append(targetsMap[donID], TargetResponse{
					BeneficiaryCategoryID: nil,
					Name:                  "Hidden institution",
					Variant:               nil,
				})
			}
		}
	}

	data := make([]DonationPublicResponse, 0, len(items))
	for _, it := range items {
		fList := foodsMap[it.ID]
		if fList == nil {
			fList = []FoodResponse{}
		}
		tList := targetsMap[it.ID]
		if tList == nil {
			tList = []TargetResponse{}
		}

		isFull := it.HeroQuota > 0 && it.Remain == 0

		data = append(data, DonationPublicResponse{
			ID:        it.ID.String(),
			EventAt:   it.EventAt.Format(time.RFC3339),
			HeroQuota: it.HeroQuota,
			Remain:    it.Remain,
			IsFull:    isFull,
			Address:   textPtr(it.Address),
			Maps:      textPtr(it.Maps),
			Message:   textPtr(it.Message),
			Status:    string(it.Status),
			Program:   "Food Rescue",
			CreatedAt: it.CreatedAt.Format(time.RFC3339),
			UpdatedAt: it.UpdatedAt.Format(time.RFC3339),
			Sponsor:   BuildPublicSponsorResponse(it.SponsorID, it.SponsorName, it.SponsorLogo, it.SponsorHidden, it.HideSponsor),
			Foods:     fList,
			Targets:   tList,
		})
	}

	totalPages := 0
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(limit)))
	}
	meta := response.ResponseMeta{
		Page:       page,
		Limit:      limit,
		Total:      int(total),
		TotalPages: totalPages,
	}
	response.PaginatedSuccess(w, http.StatusOK, "Donations retrieved successfully", data, meta)
}
