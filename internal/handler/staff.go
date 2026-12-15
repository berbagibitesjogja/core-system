package handler

import (
	"errors"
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

type StaffHandler struct {
	pool    *pgxpool.Pool
	cfg     *config.Config
	queries *dbgen.Queries
}

func NewStaffHandler(pool *pgxpool.Pool, cfg *config.Config) *StaffHandler {
	return &StaffHandler{
		pool:    pool,
		cfg:     cfg,
		queries: dbgen.New(pool),
	}
}

type StaffMemberResponse struct {
	UserID         string  `json:"user_id"`
	Email          string  `json:"email"`
	Name           string  `json:"name"`
	PhoneNumber    *string `json:"phone_number,omitempty"`
	ProfilePic     *string `json:"profile_pic,omitempty"`
	PfpExternalURL *string `json:"pfp_external_url,omitempty"`
	IsActive       bool    `json:"is_active"`
	DivisionID     int32   `json:"division_id"`
	DivisionName   string  `json:"division_name"`
	Role           string  `json:"role"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
}

type StaffVolunteerStatsResponse struct {
	TotalMembers   int64 `json:"total_members"`
	PengurusCount  int64 `json:"pengurus_count"`
	RelawanCount   int64 `json:"relawan_count"`
	DivisionsCount int64 `json:"divisions_count"`
}

func (h *StaffHandler) ListStaffHandler(w http.ResponseWriter, r *http.Request) {
	page := 1
	limit := 20

	query := r.URL.Query()
	if pageStr := query.Get("page"); pageStr != "" {
		if p, err := strconv.Atoi(pageStr); err == nil && p > 0 {
			page = p
		}
	}
	if limitStr := query.Get("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			if l > 100 {
				limit = 100
			} else {
				limit = l
			}
		}
	}
	offset := (page - 1) * limit

	var divParam pgtype.Int4
	if divStr := strings.TrimSpace(query.Get("division_id")); divStr != "" {
		if divID, err := strconv.Atoi(divStr); err == nil && divID > 0 {
			divParam = pgtype.Int4{Int32: int32(divID), Valid: true}
		} else {
			response.BadRequest(w, r, "VAL_001", "Invalid division_id filter", nil)
			return
		}
	}

	var roleParam dbgen.NullUserRole
	if roleStr := strings.TrimSpace(strings.ToLower(query.Get("role"))); roleStr != "" {
		switch roleStr {
		case string(dbgen.UserRoleSuper):
			roleParam = dbgen.NullUserRole{UserRole: dbgen.UserRoleSuper, Valid: true}
		case string(dbgen.UserRoleCore):
			roleParam = dbgen.NullUserRole{UserRole: dbgen.UserRoleCore, Valid: true}
		case string(dbgen.UserRoleStaff):
			roleParam = dbgen.NullUserRole{UserRole: dbgen.UserRoleStaff, Valid: true}
		default:
			response.BadRequest(w, r, "VAL_001", "Invalid role filter. Allowed: super, core, staff", nil)
			return
		}
	}

	var searchParam pgtype.Text
	if searchStr := strings.TrimSpace(query.Get("search")); searchStr != "" {
		searchParam = pgtype.Text{String: searchStr, Valid: true}
	}

	total, err := h.queries.CountStaff(r.Context(), dbgen.CountStaffParams{
		DivisionID: divParam,
		Role:       roleParam,
		Search:     searchParam,
	})
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to count staff members")
		return
	}

	rows, err := h.queries.ListStaff(r.Context(), dbgen.ListStaffParams{
		Limit:      int32(limit),
		Offset:     int32(offset),
		DivisionID: divParam,
		Role:       roleParam,
		Search:     searchParam,
	})
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to retrieve staff list")
		return
	}

	items := make([]StaffMemberResponse, 0, len(rows))
	for _, row := range rows {
		var phone *string
		if row.PhoneNumber.Valid {
			phone = &row.PhoneNumber.String
		}
		var pic *string
		if row.ProfilePic.Valid {
			s := uuid.UUID(row.ProfilePic.Bytes).String()
			pic = &s
		}
		var pfpExt *string
		if row.PfpExternalUrl.Valid {
			pfpExt = &row.PfpExternalUrl.String
		}

		items = append(items, StaffMemberResponse{
			UserID:         row.UserID.String(),
			Email:          row.Email,
			Name:           row.Name,
			PhoneNumber:    phone,
			ProfilePic:     pic,
			PfpExternalURL: pfpExt,
			IsActive:       row.IsActive,
			DivisionID:     row.DivisionID,
			DivisionName:   row.DivisionName,
			Role:           string(row.Role),
			CreatedAt:      row.CreatedAt.Format(time.RFC3339),
			UpdatedAt:      row.UpdatedAt.Format(time.RFC3339),
		})
	}

	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(limit) - 1) / int64(limit))
	}

	meta := response.ResponseMeta{
		Page:       page,
		Limit:      limit,
		Total:      int(total),
		TotalPages: totalPages,
	}

	response.PaginatedSuccess(w, http.StatusOK, "Staff members retrieved successfully", items, meta)
}

func (h *StaffHandler) GetStaffHandler(w http.ResponseWriter, r *http.Request) {
	idStr := strings.TrimSpace(r.PathValue("id"))
	if idStr == "" {
		response.BadRequest(w, r, "VAL_001", "Staff ID is required", nil)
		return
	}

	var targetID uuid.UUID
	if idStr == "me" {
		claims, ok := middleware.GetClaims(r.Context())
		if !ok || claims == nil {
			response.Unauthorized(w, r, "Authentication required")
			return
		}
		targetID = claims.UserID
	} else {
		parsed, err := uuid.Parse(idStr)
		if err != nil {
			response.BadRequest(w, r, "VAL_001", "Invalid staff user ID format", nil)
			return
		}
		targetID = parsed
	}

	row, err := h.queries.GetStaffDetailsByUserID(r.Context(), targetID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.NotFound(w, r, "Staff member not found")
			return
		}
		response.InternalServerError(w, r, err, "Failed to retrieve staff member")
		return
	}

	var phone *string
	if row.PhoneNumber.Valid {
		phone = &row.PhoneNumber.String
	}
	var pic *string
	if row.ProfilePic.Valid {
		s := uuid.UUID(row.ProfilePic.Bytes).String()
		pic = &s
	}
	var pfpExt *string
	if row.PfpExternalUrl.Valid {
		pfpExt = &row.PfpExternalUrl.String
	}

	response.Success(w, http.StatusOK, "Staff member retrieved successfully", StaffMemberResponse{
		UserID:         row.UserID.String(),
		Email:          row.Email,
		Name:           row.Name,
		PhoneNumber:    phone,
		ProfilePic:     pic,
		PfpExternalURL: pfpExt,
		IsActive:       row.IsActive,
		DivisionID:     row.DivisionID,
		DivisionName:   row.DivisionName,
		Role:           string(row.Role),
		CreatedAt:      row.CreatedAt.Format(time.RFC3339),
		UpdatedAt:      row.UpdatedAt.Format(time.RFC3339),
	})
}

func (h *StaffHandler) GetStaffStatsHandler(w http.ResponseWriter, r *http.Request) {
	stats, err := h.queries.GetStaffVolunteerStats(r.Context())
	if err != nil {
		response.InternalServerError(w, r, err, "Failed to retrieve staff and volunteer statistics")
		return
	}

	response.Success(w, http.StatusOK, "Staff and volunteer statistics retrieved successfully", StaffVolunteerStatsResponse{
		TotalMembers:   stats.TotalMembers,
		PengurusCount:  stats.PengurusCount,
		RelawanCount:   stats.RelawanCount,
		DivisionsCount: stats.DivisionsCount,
	})
}
