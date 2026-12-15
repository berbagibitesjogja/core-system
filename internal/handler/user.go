package handler

import (
	"encoding/json"
	"errors"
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

type UserHandler struct {
	pool    *pgxpool.Pool
	queries *dbgen.Queries
	cfg     *config.Config
}

func NewUserHandler(pool *pgxpool.Pool, cfg *config.Config) *UserHandler {
	return &UserHandler{
		pool:    pool,
		queries: dbgen.New(pool),
		cfg:     cfg,
	}
}

type UserSelfProfileResponse struct {
	ID              string  `json:"id"`
	Email           string  `json:"email"`
	Name            string  `json:"name"`
	PhoneNumber     *string `json:"phone_number"`
	Bio             *string `json:"bio"`
	Address         *string `json:"address"`
	ProfilePic      *string `json:"profile_pic"`
	IsActive        bool    `json:"is_active"`
	IsStaff         bool    `json:"is_staff"`
	Role            *string `json:"role,omitempty"`
	DivisionID      *int32  `json:"division_id,omitempty"`
	DivisionName    *string `json:"division_name,omitempty"`
	IsHero          bool    `json:"is_hero"`
	EmailVerifiedAt *string `json:"email_verified_at"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
}

func toUserSelfProfileResponse(u dbgen.GetUserWithRolesByIDRow) UserSelfProfileResponse {
	var phone *string
	if u.PhoneNumber.Valid && strings.TrimSpace(u.PhoneNumber.String) != "" {
		phone = &u.PhoneNumber.String
	}

	var bio *string
	if u.Bio.Valid && strings.TrimSpace(u.Bio.String) != "" {
		bio = &u.Bio.String
	}

	var address *string
	if u.Address.Valid && strings.TrimSpace(u.Address.String) != "" {
		address = &u.Address.String
	}

	var profilePic *string
	if u.ProfilePic.Valid {
		s := uuid.UUID(u.ProfilePic.Bytes).String()
		profilePic = &s
	} else if u.PfpExternalUrl.Valid && strings.TrimSpace(u.PfpExternalUrl.String) != "" {
		profilePic = &u.PfpExternalUrl.String
	}

	var role *string
	var divID *int32
	var divName *string
	if u.IsStaff && u.StaffRole.Valid {
		r := string(u.StaffRole.UserRole)
		role = &r
		dID := u.StaffDivisionID.Int32
		divID = &dID
		if u.StaffDivisionName.Valid {
			dName := u.StaffDivisionName.String
			divName = &dName
		}
	}

	var verifiedAt *string
	if u.EmailVerifiedAt.Valid {
		v := u.EmailVerifiedAt.Time.Format(time.RFC3339)
		verifiedAt = &v
	}

	return UserSelfProfileResponse{
		ID:              u.ID.String(),
		Email:           u.Email,
		Name:            u.Name,
		PhoneNumber:     phone,
		Bio:             bio,
		Address:         address,
		ProfilePic:      profilePic,
		IsActive:        u.IsActive,
		IsStaff:         u.IsStaff,
		Role:            role,
		DivisionID:      divID,
		DivisionName:    divName,
		IsHero:          u.IsHero,
		EmailVerifiedAt: verifiedAt,
		CreatedAt:       u.CreatedAt.Format(time.RFC3339),
		UpdatedAt:       u.UpdatedAt.Format(time.RFC3339),
	}
}

func (h *UserHandler) GetMyProfileHandler(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.GetClaims(r.Context())
	if !ok || claims == nil {
		response.Unauthorized(w, r, "Authentication required")
		return
	}

	userRow, err := h.queries.GetUserWithRolesByID(r.Context(), claims.UserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.NotFound(w, r, "User profile not found")
			return
		}
		response.InternalServerError(w, r, err, "Failed to retrieve user profile")
		return
	}

	response.Success(w, http.StatusOK, "User profile retrieved successfully", toUserSelfProfileResponse(userRow))
}

func (h *UserHandler) UpdateMyProfileHandler(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.GetClaims(r.Context())
	if !ok || claims == nil {
		response.Unauthorized(w, r, "Authentication required")
		return
	}

	existingUser, err := h.queries.GetUserWithRolesByID(r.Context(), claims.UserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.NotFound(w, r, "User profile not found")
			return
		}
		response.InternalServerError(w, r, err, "Failed to lookup user profile")
		return
	}

	var rawMap map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&rawMap); err != nil {
		response.BadRequest(w, r, "VAL_001", "Invalid request body", nil)
		return
	}

	if len(rawMap) == 0 {
		response.BadRequest(w, r, "VAL_001", "No fields provided to update", nil)
		return
	}

	newName := existingUser.Name
	newPhone := existingUser.PhoneNumber
	newBio := existingUser.Bio
	newAddress := existingUser.Address

	fieldErrors := make(map[string]string)

	if rawName, exists := rawMap["name"]; exists {
		var n string
		if err := json.Unmarshal(rawName, &n); err != nil {
			fieldErrors["name"] = "Name must be a valid string"
		} else {
			trimmed := strings.TrimSpace(n)
			if trimmed == "" {
				fieldErrors["name"] = "Name cannot be empty"
			} else if len(trimmed) > 255 {
				fieldErrors["name"] = "Name cannot exceed 255 characters"
			} else {
				newName = trimmed
			}
		}
	}

	if rawPhone, exists := rawMap["phone_number"]; exists {
		var p *string
		if err := json.Unmarshal(rawPhone, &p); err != nil {
			fieldErrors["phone_number"] = "Phone number must be a valid string or null"
		} else if p == nil || strings.TrimSpace(*p) == "" {
			newPhone = pgtype.Text{Valid: false}
		} else {
			trimmed := strings.TrimSpace(*p)
			if len(trimmed) > 20 {
				fieldErrors["phone_number"] = "Phone number cannot exceed 20 characters"
			} else {
				newPhone = pgtype.Text{String: trimmed, Valid: true}
			}
		}
	}

	if rawBio, exists := rawMap["bio"]; exists {
		var b *string
		if err := json.Unmarshal(rawBio, &b); err != nil {
			fieldErrors["bio"] = "Bio must be a valid string or null"
		} else if b == nil || strings.TrimSpace(*b) == "" {
			newBio = pgtype.Text{Valid: false}
		} else {
			trimmed := strings.TrimSpace(*b)
			if len(trimmed) > 500 {
				fieldErrors["bio"] = "Bio cannot exceed 500 characters"
			} else {
				newBio = pgtype.Text{String: trimmed, Valid: true}
			}
		}
	}

	if rawAddress, exists := rawMap["address"]; exists {
		var a *string
		if err := json.Unmarshal(rawAddress, &a); err != nil {
			fieldErrors["address"] = "Address must be a valid string or null"
		} else if a == nil || strings.TrimSpace(*a) == "" {
			newAddress = pgtype.Text{Valid: false}
		} else {
			trimmed := strings.TrimSpace(*a)
			newAddress = pgtype.Text{String: trimmed, Valid: true}
		}
	}

	if len(fieldErrors) > 0 {
		response.BadRequest(w, r, "VAL_001", "Validation failed", fieldErrors)
		return
	}

	err = h.queries.UpdateUserSelfProfile(r.Context(), dbgen.UpdateUserSelfProfileParams{
		ID:          claims.UserID,
		Name:        newName,
		PhoneNumber: newPhone,
		Bio:         newBio,
		Address:     newAddress,
	})
	if err != nil {
		if response.HandleDBError(w, r, err) {
			return
		}
		response.InternalServerError(w, r, err, "Failed to update user profile")
		return
	}

	updatedUser, err := h.queries.GetUserWithRolesByID(r.Context(), claims.UserID)
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to fetch updated profile")
		return
	}

	response.Success(w, http.StatusOK, "User profile updated successfully", toUserSelfProfileResponse(updatedUser))
}
