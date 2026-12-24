package routes

import (
	"net/http"

	"github.com/berbagibitesjogja/core-system/internal/handler"
)

func HeroRoutes(mux *http.ServeMux, routerCfg RouterConfig, mw RouteMiddlewares) {
	heroHandler := handler.NewHeroHandler(routerCfg.Pool, routerCfg.Config)

	mux.Handle("POST /api/v1/heroes/me", mw.Auth(http.HandlerFunc(heroHandler.BecomeHeroHandler)))
	mux.Handle("GET /api/v1/heroes/me", mw.HeroOnly(http.HandlerFunc(heroHandler.GetMyHeroProfileHandler)))
	mux.Handle("GET /api/v1/heroes/{id}/categories", mw.StaffOnly(http.HandlerFunc(heroHandler.ListHeroCategoriesHandler)))
	mux.Handle("POST /api/v1/heroes/{id}/categories", mw.StaffOnly(http.HandlerFunc(heroHandler.AddHeroCategoryHandler)))
	mux.Handle("DELETE /api/v1/heroes/{id}/categories/{category_id}", mw.StaffOnly(http.HandlerFunc(heroHandler.RemoveHeroCategoryHandler)))
}
