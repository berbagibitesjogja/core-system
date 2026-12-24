package routes

import (
	"net/http"

	"github.com/berbagibitesjogja/core-system/internal/handler"
)

func UserRoutes(mux *http.ServeMux, routerCfg RouterConfig, mw RouteMiddlewares) {
	userHandler := handler.NewUserHandler(routerCfg.Pool, routerCfg.Config)

	mux.Handle("GET /api/v1/users/me", mw.Auth(http.HandlerFunc(userHandler.GetMyProfileHandler)))
	mux.Handle("PATCH /api/v1/users/me", mw.Auth(http.HandlerFunc(userHandler.UpdateMyProfileHandler)))
}
