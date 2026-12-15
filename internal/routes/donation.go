package routes

import (
	"net/http"

	"github.com/berbagibitesjogja/core-system/internal/handler"
)

func DonationRoutes(mux *http.ServeMux, routerCfg RouterConfig, mw RouteMiddlewares) {
	donationHandler := handler.NewDonationHandler(routerCfg.Pool, routerCfg.Config)

	mux.Handle("GET /api/v1/donations", mw.OptionalAuth(http.HandlerFunc(donationHandler.ListDonationsHandler)))
	mux.Handle("GET /api/v1/donations/stats", http.HandlerFunc(donationHandler.GetGlobalDonationStatsHandler))
	mux.Handle("POST /api/v1/donations", mw.OperationalOnly(http.HandlerFunc(donationHandler.CreateDonationHandler)))
	mux.Handle("GET /api/v1/donations/{id}", mw.OptionalAuth(http.HandlerFunc(donationHandler.GetDonationByIDHandler)))
	mux.Handle("PATCH /api/v1/donations/{id}", mw.OperationalOnly(http.HandlerFunc(donationHandler.UpdateDonationHandler)))
	mux.Handle("DELETE /api/v1/donations/{id}", mw.OperationalOnly(http.HandlerFunc(donationHandler.DeleteDonationHandler)))

	// Super + Operational
	mux.Handle("POST /api/v1/donations/{id}/publish", mw.OperationalOnly(http.HandlerFunc(donationHandler.PublishDonationHandler)))
	mux.Handle("POST /api/v1/donations/{id}/close", mw.OperationalOnly(http.HandlerFunc(donationHandler.CloseDonationHandler)))
	mux.Handle("POST /api/v1/donations/{id}/reopen", mw.OperationalOnly(http.HandlerFunc(donationHandler.ReopenDonationHandler)))
	mux.Handle("POST /api/v1/donations/{id}/complete", mw.OperationalOnly(http.HandlerFunc(donationHandler.CompleteDonationHandler)))
	mux.Handle("POST /api/v1/donations/{id}/cancel", mw.OperationalOnly(http.HandlerFunc(donationHandler.CancelDonationHandler)))
}
