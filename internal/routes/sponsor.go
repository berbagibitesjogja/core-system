package routes

import (
	"net/http"

	"github.com/berbagibitesjogja/core-system/internal/handler"
)

func SponsorRoutes(mux *http.ServeMux, routerCfg RouterConfig, mw RouteMiddlewares) {
	sponsorHandler := handler.NewSponsorHandler(routerCfg.Pool, routerCfg.Config)

	mux.Handle("GET /api/v1/sponsors", mw.OptionalAuth(http.HandlerFunc(sponsorHandler.ListSponsorsHandler)))
	mux.Handle("GET /api/v1/sponsors/{id}", mw.OptionalAuth(http.HandlerFunc(sponsorHandler.GetSponsorByIDHandler)))
	mux.Handle("GET /api/v1/sponsors/{id}/stats", mw.StaffOnly(http.HandlerFunc(sponsorHandler.GetSponsorStatsHandler)))
	mux.Handle("POST /api/v1/sponsors", mw.OperationalOnly(http.HandlerFunc(sponsorHandler.CreateSponsorHandler)))
	mux.Handle("PATCH /api/v1/sponsors/{id}", mw.OperationalOnly(http.HandlerFunc(sponsorHandler.UpdateSponsorHandler)))
	mux.Handle("DELETE /api/v1/sponsors/{id}", mw.OperationalOnly(http.HandlerFunc(sponsorHandler.DeleteSponsorHandler)))
}
