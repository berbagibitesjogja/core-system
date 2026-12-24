package routes

import (
	"net/http"

	"github.com/berbagibitesjogja/core-system/internal/handler"
)

func FoodItemRoutes(mux *http.ServeMux, routerCfg RouterConfig, mw RouteMiddlewares) {
	foodItemHandler := handler.NewFoodItemHandler(routerCfg.Pool, routerCfg.Config)

	mux.HandleFunc("GET /api/v1/food-items", foodItemHandler.ListFoodItemsHandler)
	mux.HandleFunc("GET /api/v1/food-items/{id}", foodItemHandler.GetFoodItemByIDHandler)
	mux.Handle("POST /api/v1/food-items", mw.OperationalOnly(http.HandlerFunc(foodItemHandler.CreateFoodItemHandler)))
	mux.Handle("PATCH /api/v1/food-items/{id}", mw.OperationalOnly(http.HandlerFunc(foodItemHandler.UpdateFoodItemHandler)))
	mux.Handle("DELETE /api/v1/food-items/{id}", mw.OperationalOnly(http.HandlerFunc(foodItemHandler.DeleteFoodItemHandler)))
}
