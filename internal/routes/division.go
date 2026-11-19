package routes

import (
	"net/http"

	"github.com/berbagibitesjogja/core-system/internal/handler"
)

func DivisionRoutes(mux *http.ServeMux, routerCfg RouterConfig, mw RouteMiddlewares) {
	divisionHandler := handler.NewDivisionHandler(routerCfg.Pool, routerCfg.Config)

	mux.Handle("GET /api/v1/divisions", mw.StaffOnly(http.HandlerFunc(divisionHandler.ListDivisionsHandler)))
}
