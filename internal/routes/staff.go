package routes

import (
	"net/http"

	"github.com/berbagibitesjogja/core-system/internal/handler"
)

func StaffRoutes(mux *http.ServeMux, routerCfg RouterConfig, mw RouteMiddlewares) {
	staffHandler := handler.NewStaffHandler(routerCfg.Pool, routerCfg.Config)

	mux.Handle("GET /api/v1/staff", mw.StaffOnly(http.HandlerFunc(staffHandler.ListStaffHandler)))
	mux.Handle("GET /api/v1/staff/stats", mw.StaffOnly(http.HandlerFunc(staffHandler.GetStaffStatsHandler)))
	mux.Handle("GET /api/v1/staff/{id}", mw.StaffOnly(http.HandlerFunc(staffHandler.GetStaffHandler)))
	mux.Handle("PATCH /api/v1/staff/me", mw.StaffOnly(http.HandlerFunc(staffHandler.SelfDemoteStaffHandler)))
	mux.Handle("DELETE /api/v1/staff/me", mw.StaffOnly(http.HandlerFunc(staffHandler.ResignStaffHandler)))
	mux.Handle("PATCH /api/v1/staff/{id}", mw.StaffOnly(http.HandlerFunc(staffHandler.UpdateStaffHandler)))
	mux.Handle("DELETE /api/v1/staff/{id}", mw.StaffOnly(http.HandlerFunc(staffHandler.KickStaffHandler)))
}
