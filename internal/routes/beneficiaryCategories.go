package routes

import (
	"net/http"

	"github.com/berbagibitesjogja/core-system/internal/handler"
)

func BeneficiaryCategoryRoutes(mux *http.ServeMux, routerCfg RouterConfig, mw RouteMiddlewares) {
	beneficiaryCategoryHandler := handler.NewBeneficiaryCategoryHandler(routerCfg.Pool, routerCfg.Config)

	mux.Handle("GET /api/v1/beneficiary-categories", mw.OptionalAuth(http.HandlerFunc(beneficiaryCategoryHandler.ListBeneficiaryCategoriesHandler)))
	mux.Handle("GET /api/v1/beneficiary-categories/{id}", mw.OptionalAuth(http.HandlerFunc(beneficiaryCategoryHandler.GetBeneficiaryCategoryByIDHandler)))
	mux.Handle("POST /api/v1/beneficiary-categories", mw.StaffOnly(http.HandlerFunc(beneficiaryCategoryHandler.CreateBeneficiaryCategoryHandler)))
	mux.Handle("PATCH /api/v1/beneficiary-categories/{id}", mw.StaffOnly(http.HandlerFunc(beneficiaryCategoryHandler.UpdateBeneficiaryCategoryHandler)))
	mux.Handle("DELETE /api/v1/beneficiary-categories/{id}", mw.StaffOnly(http.HandlerFunc(beneficiaryCategoryHandler.DeleteBeneficiaryCategoryHandler)))
}
