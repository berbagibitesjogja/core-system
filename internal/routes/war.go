package routes

import (
	"net/http"

	"github.com/berbagibitesjogja/core-system/internal/handler"
)

func HeroWarRoutes(mux *http.ServeMux, routerCfg RouterConfig, mw RouteMiddlewares) {
	heroWarHandler := handler.NewHeroWarHandler(routerCfg.Pool, routerCfg.Config)

	mux.Handle("POST /api/v1/donations/{id}/claim", mw.HeroOnly(http.HandlerFunc(heroWarHandler.ClaimDonationHandler)))
	mux.Handle("POST /api/v1/donations/{id}/cancel-claim", mw.HeroOnly(http.HandlerFunc(heroWarHandler.CancelClaimHandler)))
	mux.Handle("POST /api/v1/donations/{id}/check-in", mw.HeroOnly(http.HandlerFunc(heroWarHandler.HeroSelfCheckInHandler)))
	mux.Handle("GET /api/v1/heroes/me/reservations", mw.HeroOnly(http.HandlerFunc(heroWarHandler.ListReservationsHandler)))
}

func StaffWarRoutes(mux *http.ServeMux, routerCfg RouterConfig, mw RouteMiddlewares) {
	staffWarHandler := handler.NewStaffWarHandler(routerCfg.Pool, routerCfg.Config)

	mux.Handle("POST /api/v1/donations/{id}/war-slots", mw.OperationalOnly(http.HandlerFunc(staffWarHandler.ConfigureWarSlotsHandler)))
	mux.Handle("GET /api/v1/donations/{id}/war-slots", mw.StaffOnly(http.HandlerFunc(staffWarHandler.ListWarSlotsHandler)))
	mux.Handle("PATCH /api/v1/donations/{id}/war-slots/{slot_id}", mw.OperationalOnly(http.HandlerFunc(staffWarHandler.UpdateWarSlotHandler)))
	mux.Handle("DELETE /api/v1/donations/{id}/war-slots/{slot_id}", mw.OperationalOnly(http.HandlerFunc(staffWarHandler.DeleteWarSlotHandler)))
	mux.Handle("POST /api/v1/donations/{id}/war-slots/{slot_id}/claim", mw.StaffOnly(http.HandlerFunc(staffWarHandler.ClaimStaffSlotHandler)))
	mux.Handle("POST /api/v1/donations/{id}/war-slots/{slot_id}/cancel", mw.StaffOnly(http.HandlerFunc(staffWarHandler.CancelStaffSlotHandler)))
	mux.Handle("POST /api/v1/donations/{id}/war-slots/{slot_id}/check-in", mw.StaffOnly(http.HandlerFunc(staffWarHandler.StaffSelfCheckInHandler)))
}
