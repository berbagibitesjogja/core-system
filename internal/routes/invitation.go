package routes

import (
	"net/http"

	"github.com/berbagibitesjogja/core-system/internal/handler"
	"github.com/berbagibitesjogja/core-system/internal/mailer"
)

func InvitationRoutes(mux *http.ServeMux, routerCfg RouterConfig, m *mailer.Mailer, mw RouteMiddlewares) {
	invitationHandler := handler.NewInvitationHandler(routerCfg.Pool, routerCfg.Config, m)

	mux.HandleFunc("GET /api/v1/invitations/validate", invitationHandler.ValidateInvitationHandler)
	mux.Handle("POST /api/v1/invitations", mw.StaffOnly(http.HandlerFunc(invitationHandler.CreateInvitationHandler)))
	mux.Handle("POST /api/v1/invitations/accept", mw.Auth(http.HandlerFunc(invitationHandler.AcceptInvitationHandler)))
}
