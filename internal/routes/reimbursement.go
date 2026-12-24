package routes

import (
	"net/http"

	"github.com/berbagibitesjogja/core-system/internal/handler"
)

func ReimbursementRoutes(mux *http.ServeMux, routerCfg RouterConfig, mw RouteMiddlewares) {
	reimbursementHandler := handler.NewReimbursementHandler(routerCfg.Pool, routerCfg.Config)

	mux.Handle("POST /api/v1/reimbursements", mw.StaffOnly(http.HandlerFunc(reimbursementHandler.CreateReimbursementHandler)))
	mux.Handle("GET /api/v1/reimbursements", mw.StaffOnly(http.HandlerFunc(reimbursementHandler.ListReimbursementsHandler)))
	mux.Handle("GET /api/v1/reimbursements/stats", mw.StaffOnly(http.HandlerFunc(reimbursementHandler.GetReimbursementStatsHandler)))
	mux.Handle("GET /api/v1/reimbursements/{id}", mw.StaffOnly(http.HandlerFunc(reimbursementHandler.GetReimbursementByIDHandler)))
	mux.Handle("PATCH /api/v1/reimbursements/{id}", mw.StaffOnly(http.HandlerFunc(reimbursementHandler.UpdateReimbursementHandler)))
	mux.Handle("DELETE /api/v1/reimbursements/{id}", mw.StaffOnly(http.HandlerFunc(reimbursementHandler.DeleteReimbursementHandler)))
}
