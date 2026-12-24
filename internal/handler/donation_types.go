package handler

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/berbagibitesjogja/core-system/internal/dbgen"
	"github.com/berbagibitesjogja/core-system/internal/response"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type FoodItemInput struct {
	FoodItemID int32   `json:"food_item_id"`
	Quantity   float64 `json:"quantity"`
	Unit       string  `json:"unit"`
	IsSpoiled  *bool   `json:"is_spoiled,omitempty"`
	Notes      *string `json:"notes,omitempty"`
}

type CreateDonationRequest struct {
	SponsorID              string          `json:"sponsor_id"`
	EventAt                string          `json:"event_at"`
	Quota                  int             `json:"quota"`
	HeroQuota              *int            `json:"hero_quota,omitempty"`
	Address                *string         `json:"address,omitempty"`
	Maps                   *string         `json:"maps,omitempty"`
	Message                *string         `json:"message,omitempty"`
	Program                *string         `json:"program,omitempty"`
	DocumentationURL       *string         `json:"documentation_url,omitempty"`
	HideFromPublic         *bool           `json:"hide_from_public,omitempty"`
	HideSponsor            *bool           `json:"hide_sponsor,omitempty"`
	EnableQrCheckin        *bool           `json:"enable_qr_checkin,omitempty"`
	Foods                  []FoodItemInput `json:"foods"`
	BeneficiaryCategoryIDs []string        `json:"beneficiary_category_ids"`
}

type UpdateDonationRequest struct {
	SponsorID              *string         `json:"sponsor_id,omitempty"`
	EventAt                *string         `json:"event_at,omitempty"`
	Quota                  *int            `json:"quota,omitempty"`
	HeroQuota              *int            `json:"hero_quota,omitempty"`
	Address                *string         `json:"address,omitempty"`
	Maps                   *string         `json:"maps,omitempty"`
	Message                *string         `json:"message,omitempty"`
	Program                *string         `json:"program,omitempty"`
	DocumentationURL       *string         `json:"documentation_url,omitempty"`
	HideFromPublic         *bool           `json:"hide_from_public,omitempty"`
	HideSponsor            *bool           `json:"hide_sponsor,omitempty"`
	EnableQrCheckin        *bool           `json:"enable_qr_checkin,omitempty"`
	Foods                  []FoodItemInput `json:"foods,omitempty"`
	BeneficiaryCategoryIDs []string        `json:"beneficiary_category_ids,omitempty"`
}

type FoodResponse struct {
	FoodItemID int32   `json:"food_item_id"`
	Name       string  `json:"name"`
	Quantity   float64 `json:"quantity"`
	Unit       string  `json:"unit"`
	IsSpoiled  bool    `json:"is_spoiled"`
	Notes      *string `json:"notes,omitempty"`
}

type TargetResponse struct {
	BeneficiaryCategoryID *string `json:"beneficiary_category_id"`
	Name                  string  `json:"name"`
	Variant               *string `json:"variant"`
}

type StaffSponsorResponse struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Logo          *string `json:"logo"`
	Hidden        bool    `json:"hidden"`
	HideDonations bool    `json:"hide_donations"`
	IsDeleted     bool    `json:"is_deleted"`
	Email         *string `json:"email"`
	Phone         *string `json:"phone"`
	Address       *string `json:"address"`
}

type PublicSponsorResponse struct {
	ID   *string `json:"id"`
	Name string  `json:"name"`
	Logo *string `json:"logo"`
}

type CreatedByResponse struct {
	ID    string  `json:"id"`
	Email *string `json:"email,omitempty"`
}

type DonationStaffResponse struct {
	ID             string               `json:"id"`
	EventAt        string               `json:"event_at"`
	Quota          int32                `json:"quota"`
	HeroQuota      int32                `json:"hero_quota"`
	Remain         int32                `json:"remain"`
	Address        *string              `json:"address,omitempty"`
	Maps           *string              `json:"maps,omitempty"`
	Message        *string              `json:"message,omitempty"`
	Status           string               `json:"status"`
	Program          string               `json:"program"`
	DocumentationURL *string              `json:"documentation_url,omitempty"`
	HideFromPublic   bool                 `json:"hide_from_public"`
	HideSponsor      bool                 `json:"hide_sponsor"`
	EnableQrCheckin  bool                 `json:"enable_qr_checkin"`
	QrToken          *string              `json:"qr_token,omitempty"`
	CreatedAt        string               `json:"created_at"`
	UpdatedAt      string               `json:"updated_at"`
	Sponsor        StaffSponsorResponse `json:"sponsor"`
	CreatedBy      *CreatedByResponse   `json:"created_by,omitempty"`
	Foods          []FoodResponse       `json:"foods"`
	Targets        []TargetResponse     `json:"targets"`
}

type DonationPublicResponse struct {
	ID        string                `json:"id"`
	EventAt   string                `json:"event_at"`
	HeroQuota int32                 `json:"hero_quota"`
	Remain    int32                 `json:"remain"`
	IsFull    bool                  `json:"is_full"`
	Address   *string               `json:"address,omitempty"`
	Maps      *string               `json:"maps,omitempty"`
	Message   *string               `json:"message,omitempty"`
	Status           string                `json:"status"`
	Program          string                `json:"program"`
	DocumentationURL *string               `json:"documentation_url,omitempty"`
	CreatedAt        string                `json:"created_at"`
	UpdatedAt string                `json:"updated_at"`
	Sponsor   PublicSponsorResponse `json:"sponsor"`
	Foods     []FoodResponse        `json:"foods"`
	Targets   []TargetResponse      `json:"targets"`
}

var validDonationPrograms = map[string]dbgen.DonationProgram{
	"Food Rescue": dbgen.DonationProgramFoodRescue,
	"CSR":         dbgen.DonationProgramCSR,
}

var validFoodUnits = map[string]dbgen.FoodUnit{
	"kg":      dbgen.FoodUnitKg,
	"g":       dbgen.FoodUnitG,
	"l":       dbgen.FoodUnitL,
	"ml":      dbgen.FoodUnitMl,
	"portion": dbgen.FoodUnitPortion,
	"pack":    dbgen.FoodUnitPack,
	"piece":   dbgen.FoodUnitPiece,
}

func ValidateCreateDonationRequest(req CreateDonationRequest) (uuid.UUID, time.Time, int32, int32, bool, bool, map[string]string) {
	fieldErrors := make(map[string]string)

	var sponsorUUID uuid.UUID
	trimmedSponsorID := strings.TrimSpace(req.SponsorID)
	if trimmedSponsorID == "" {
		fieldErrors["sponsor_id"] = "Sponsor ID is required"
	} else {
		parsed, err := uuid.Parse(trimmedSponsorID)
		if err != nil {
			fieldErrors["sponsor_id"] = "Invalid sponsor ID format"
		} else {
			sponsorUUID = parsed
		}
	}

	var eventTime time.Time
	trimmedEventAt := strings.TrimSpace(req.EventAt)
	if trimmedEventAt == "" {
		fieldErrors["event_at"] = "Event datetime is required"
	} else {
		t, err := time.Parse(time.RFC3339, trimmedEventAt)
		if err != nil {
			fieldErrors["event_at"] = "Event datetime must be in valid RFC3339 format"
		} else {
			eventTime = t
		}
	}

	if req.Quota <= 0 {
		fieldErrors["quota"] = "Quota must be greater than zero"
	}
	quota := int32(req.Quota)

	heroQuota := int32(0)
	if req.HeroQuota != nil {
		if *req.HeroQuota < 0 {
			fieldErrors["hero_quota"] = "Hero quota cannot be negative"
		} else if *req.HeroQuota > req.Quota {
			fieldErrors["hero_quota"] = "Hero quota cannot exceed total quota"
		} else {
			heroQuota = int32(*req.HeroQuota)
		}
	}

	if req.Address != nil && len(strings.TrimSpace(*req.Address)) > 500 {
		fieldErrors["address"] = "Address cannot exceed 500 characters"
	}

	if len(req.Foods) == 0 {
		fieldErrors["foods"] = "At least one food item is required"
	} else {
		seenFoodItems := make(map[int32]bool)
		for _, f := range req.Foods {
			if f.FoodItemID <= 0 {
				fieldErrors["foods"] = "Invalid food item ID"
				break
			}
			if f.Quantity <= 0 {
				fieldErrors["foods"] = "Food item quantity must be greater than zero"
				break
			}
			unitClean := strings.ToLower(strings.TrimSpace(f.Unit))
			if _, ok := validFoodUnits[unitClean]; !ok {
				fieldErrors["foods"] = "Invalid food unit. Must be one of: kg, g, l, ml, portion, pack, piece"
				break
			}
			if seenFoodItems[f.FoodItemID] {
				fieldErrors["foods"] = fmt.Sprintf("Duplicate food item ID %d in food list", f.FoodItemID)
				break
			}
			seenFoodItems[f.FoodItemID] = true
		}
	}

	if len(req.BeneficiaryCategoryIDs) > 0 {
		seenTargets := make(map[uuid.UUID]bool)
		for _, tStr := range req.BeneficiaryCategoryIDs {
			parsed, err := uuid.Parse(strings.TrimSpace(tStr))
			if err != nil {
				fieldErrors["beneficiary_category_ids"] = "Invalid beneficiary category ID format"
				break
			}
			if seenTargets[parsed] {
				fieldErrors["beneficiary_category_ids"] = fmt.Sprintf("Duplicate beneficiary category ID %s in target list", parsed.String())
				break
			}
			seenTargets[parsed] = true
		}
	}

	hideFromPublic := true
	if req.HideFromPublic != nil {
		hideFromPublic = *req.HideFromPublic
	}

	hideSponsor := false
	if req.HideSponsor != nil {
		hideSponsor = *req.HideSponsor
	}

	return sponsorUUID, eventTime, quota, heroQuota, hideFromPublic, hideSponsor, fieldErrors
}

func ValidateUpdateDonationRequest(req UpdateDonationRequest) (
	sponsorUUID *uuid.UUID,
	eventTime *time.Time,
	fieldErrors map[string]string,
) {
	fieldErrors = make(map[string]string)

	if req.SponsorID != nil {
		trimmed := strings.TrimSpace(*req.SponsorID)
		if trimmed == "" {
			fieldErrors["sponsor_id"] = "Sponsor ID cannot be empty"
		} else {
			parsed, err := uuid.Parse(trimmed)
			if err != nil {
				fieldErrors["sponsor_id"] = "Invalid sponsor ID format"
			} else {
				sponsorUUID = &parsed
			}
		}
	}

	if req.EventAt != nil {
		trimmed := strings.TrimSpace(*req.EventAt)
		if trimmed == "" {
			fieldErrors["event_at"] = "Event datetime cannot be empty"
		} else {
			t, err := time.Parse(time.RFC3339, trimmed)
			if err != nil {
				fieldErrors["event_at"] = "Event datetime must be in valid RFC3339 format"
			} else {
				eventTime = &t
			}
		}
	}

	if req.Quota != nil {
		if *req.Quota <= 0 {
			fieldErrors["quota"] = "Quota must be greater than zero"
		}
	}

	if req.HeroQuota != nil {
		if *req.HeroQuota < 0 {
			fieldErrors["hero_quota"] = "Hero quota cannot be negative"
		}
	}

	if req.Address != nil && len(strings.TrimSpace(*req.Address)) > 500 {
		fieldErrors["address"] = "Address cannot exceed 500 characters"
	}

	if req.Foods != nil {
		if len(req.Foods) == 0 {
			fieldErrors["foods"] = "At least one food item is required"
		} else {
			seenFoodItems := make(map[int32]bool)
			for _, f := range req.Foods {
				if f.FoodItemID <= 0 {
					fieldErrors["foods"] = "Invalid food item ID"
					break
				}
				if f.Quantity <= 0 {
					fieldErrors["foods"] = "Food item quantity must be greater than zero"
					break
				}
				unitClean := strings.ToLower(strings.TrimSpace(f.Unit))
				if _, ok := validFoodUnits[unitClean]; !ok {
					fieldErrors["foods"] = "Invalid food unit. Must be one of: kg, g, l, ml, portion, pack, piece"
					break
				}
				if seenFoodItems[f.FoodItemID] {
					fieldErrors["foods"] = fmt.Sprintf("Duplicate food item ID %d in food list", f.FoodItemID)
					break
				}
				seenFoodItems[f.FoodItemID] = true
			}
		}
	}

	if req.BeneficiaryCategoryIDs != nil && len(req.BeneficiaryCategoryIDs) > 0 {
		seenTargets := make(map[uuid.UUID]bool)
		for _, tStr := range req.BeneficiaryCategoryIDs {
			parsed, err := uuid.Parse(strings.TrimSpace(tStr))
			if err != nil {
				fieldErrors["beneficiary_category_ids"] = "Invalid beneficiary category ID format"
				break
			}
			if seenTargets[parsed] {
				fieldErrors["beneficiary_category_ids"] = fmt.Sprintf("Duplicate beneficiary category ID %s in target list", parsed.String())
				break
			}
			seenTargets[parsed] = true
		}
	}

	return sponsorUUID, eventTime, fieldErrors
}

func BuildStaffSponsorResponse(sponsorID uuid.UUID, name string, logo pgtype.UUID, hidden, hideDonations, isDeleted bool, email, phone, address pgtype.Text) StaffSponsorResponse {
	var logoStr *string
	if logo.Valid {
		str := uuid.UUID(logo.Bytes).String()
		logoStr = &str
	}

	var emailStr *string
	if email.Valid {
		emailStr = &email.String
	}

	var phoneStr *string
	if phone.Valid {
		phoneStr = &phone.String
	}

	var addressStr *string
	if address.Valid {
		addressStr = &address.String
	}

	return StaffSponsorResponse{
		ID:            sponsorID.String(),
		Name:          name,
		Logo:          logoStr,
		Hidden:        hidden,
		HideDonations: hideDonations,
		IsDeleted:     isDeleted,
		Email:         emailStr,
		Phone:         phoneStr,
		Address:       addressStr,
	}
}

func BuildPublicSponsorResponse(sponsorID uuid.UUID, name string, logo pgtype.UUID, sponsorHidden, donationHideSponsor bool) PublicSponsorResponse {

	if donationHideSponsor || sponsorHidden {
		return PublicSponsorResponse{
			ID:   nil,
			Name: "Generous sponsor",
			Logo: nil,
		}
	}

	idStr := sponsorID.String()
	var logoStr *string
	if logo.Valid {
		str := uuid.UUID(logo.Bytes).String()
		logoStr = &str
	}

	return PublicSponsorResponse{
		ID:   &idStr,
		Name: name,
		Logo: logoStr,
	}
}

func textPtr(t pgtype.Text) *string {
	if t.Valid {
		return &t.String
	}
	return nil
}

func buildFoodResponses(foodsList []dbgen.ListFoodsByDonationIDRow) []FoodResponse {
	foodResponses := make([]FoodResponse, 0, len(foodsList))
	for _, fl := range foodsList {
		foodResponses = append(foodResponses, FoodResponse{
			FoodItemID: fl.FoodItemID,
			Name:       fl.FoodName,
			Quantity:   NumericToFloat64(fl.Quantity),
			Unit:       string(fl.Unit),
			IsSpoiled:  fl.IsSpoiled,
			Notes:      textPtr(fl.Notes),
		})
	}
	return foodResponses
}

func buildTargetResponses(targetsList []dbgen.ListTargetsByDonationIDRow, isStaff bool) []TargetResponse {
	targetResponses := make([]TargetResponse, 0, len(targetsList))
	hasHidden := false
	for _, tl := range targetsList {
		if !isStaff && tl.CategoryHidden {
			hasHidden = true
			continue
		}
		catID := tl.BeneficiaryCategoryID.String()
		variant := string(tl.CategoryVariant)
		targetResponses = append(targetResponses, TargetResponse{
			BeneficiaryCategoryID: &catID,
			Name:                  tl.CategoryName,
			Variant:               &variant,
		})
	}
	if !isStaff && hasHidden {
		targetResponses = append(targetResponses, TargetResponse{
			BeneficiaryCategoryID: nil,
			Name:                  "Hidden institution",
			Variant:               nil,
		})
	}
	return targetResponses
}

func buildDonationStaffResponse(details dbgen.GetDonationDetailsByIDRow, foods []FoodResponse, targets []TargetResponse) DonationStaffResponse {
	var createdByResp *CreatedByResponse
	if details.CreatedBy.Valid {
		cID := uuid.UUID(details.CreatedBy.Bytes).String()
		var cEmail *string
		if details.CreatedByEmail.Valid {
			cEmail = &details.CreatedByEmail.String
		}
		createdByResp = &CreatedByResponse{
			ID:    cID,
			Email: cEmail,
		}
	}

	return DonationStaffResponse{
		ID:             details.ID.String(),
		EventAt:        details.EventAt.Format(time.RFC3339),
		Quota:          details.Quota,
		HeroQuota:      details.HeroQuota,
		Remain:         details.Remain,
		Address:        textPtr(details.Address),
		Maps:           textPtr(details.Maps),
		Message:        textPtr(details.Message),
		Status:           string(details.Status),
		Program:          string(details.Program),
		DocumentationURL: textPtr(details.DocumentationUrl),
		HideFromPublic:   details.HideFromPublic,
		HideSponsor:      details.HideSponsor,
		EnableQrCheckin:  details.EnableQrCheckin,
		QrToken:          textPtr(details.QrToken),
		CreatedAt:        details.CreatedAt.Format(time.RFC3339),
		UpdatedAt:      details.UpdatedAt.Format(time.RFC3339),
		Sponsor:        BuildStaffSponsorResponse(details.SponsorID, details.SponsorName, details.SponsorLogo, details.SponsorHidden, details.SponsorHideDonations, details.SponsorDeletedAt.Valid, details.SponsorEmail, details.SponsorPhone, details.SponsorAddress),
		CreatedBy:      createdByResp,
		Foods:          foods,
		Targets:        targets,
	}
}

func buildDonationPublicResponse(details dbgen.GetDonationDetailsByIDRow, foods []FoodResponse, targets []TargetResponse) DonationPublicResponse {
	isFull := details.HeroQuota > 0 && details.Remain == 0

	return DonationPublicResponse{
		ID:        details.ID.String(),
		EventAt:   details.EventAt.Format(time.RFC3339),
		HeroQuota: details.HeroQuota,
		Remain:    details.Remain,
		IsFull:    isFull,
		Address:   textPtr(details.Address),
		Maps:      textPtr(details.Maps),
		Message:   textPtr(details.Message),
		Status:           string(details.Status),
		Program:          string(details.Program),
		DocumentationURL: textPtr(details.DocumentationUrl),
		CreatedAt:        details.CreatedAt.Format(time.RFC3339),
		UpdatedAt: details.UpdatedAt.Format(time.RFC3339),
		Sponsor:   BuildPublicSponsorResponse(details.SponsorID, details.SponsorName, details.SponsorLogo, details.SponsorHidden || details.SponsorHideDonations || details.SponsorDeletedAt.Valid, details.HideSponsor),
		Foods:     foods,
		Targets:   targets,
	}
}

type GlobalDonationStatsResponse struct {
	TotalDonationsCompleted  int64   `json:"total_donations_completed"`
	TotalSponsorsActive      int64   `json:"total_sponsors_active"`
	TotalBeneficiariesServed int64   `json:"total_beneficiaries_served"`
	TotalWeightKg            float64 `json:"total_weight_kg"`
	TotalVolumeLiters        float64 `json:"total_volume_liters"`
	TotalPortions            float64 `json:"total_portions"`
}

func (h *DonationHandler) GetGlobalDonationStatsHandler(w http.ResponseWriter, r *http.Request) {
	stats, err := h.queries.GetGlobalDonationStats(r.Context())
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to retrieve global donation statistics")
		return
	}

	weightKg := NumericToFloat64(stats.TotalWeightKg)
	volumeLiters := NumericToFloat64(stats.TotalVolumeLiters)
	portions := NumericToFloat64(stats.TotalPortions)

	resp := GlobalDonationStatsResponse{
		TotalDonationsCompleted:  stats.TotalDonationsCompleted,
		TotalSponsorsActive:      stats.TotalSponsorsActive,
		TotalBeneficiariesServed: stats.TotalBeneficiariesServed,
		TotalWeightKg:            weightKg,
		TotalVolumeLiters:        volumeLiters,
		TotalPortions:            portions,
	}

	response.Success(w, http.StatusOK, "Global donation statistics retrieved successfully", resp)
}
