package routes

import (
	"net/http"

	"github.com/berbagibitesjogja/core-system/internal/config"
	"github.com/berbagibitesjogja/core-system/internal/database"
	"github.com/berbagibitesjogja/core-system/internal/mailer"
	"github.com/berbagibitesjogja/core-system/internal/middleware"
	"github.com/berbagibitesjogja/core-system/internal/response"
	"github.com/jackc/pgx/v5/pgxpool"
)

type RouterConfig struct {
	Pool   *pgxpool.Pool
	Config *config.Config
}

type RouteMiddlewares struct {
	Auth            func(http.Handler) http.Handler
	OptionalAuth    func(http.Handler) http.Handler
	StaffOnly       func(http.Handler) http.Handler
	HeroOnly        func(http.Handler) http.Handler
	OperationalOnly func(http.Handler) http.Handler
	CoreOnly        func(http.Handler) http.Handler
}

func NewRouteMiddlewares(cfg *config.Config) RouteMiddlewares {
	jwtSecret := cfg.AppConfig.JWTSecret
	authMiddleware := middleware.Authenticate(jwtSecret)
	optionalAuth := middleware.OptionalAuthenticate(jwtSecret)

	return RouteMiddlewares{
		Auth:         authMiddleware,
		OptionalAuth: optionalAuth,
		StaffOnly: func(h http.Handler) http.Handler {
			return authMiddleware(middleware.RequireStaff(h))
		},
		HeroOnly: func(h http.Handler) http.Handler {
			return authMiddleware(middleware.RequireHero(h))
		},
		OperationalOnly: func(h http.Handler) http.Handler {
			return authMiddleware(middleware.RequireOperationalStaff(cfg.AppConfig.DivisionOperational)(h))
		},
		CoreOnly: func(h http.Handler) http.Handler {
			return authMiddleware(middleware.RequireCoreStaff(h))
		},
	}
}

func NewRouter(routerCfg RouterConfig) http.Handler {
	mux := http.NewServeMux()

	// Health check endpoint
	mux.HandleFunc("/health", HealthCheckHandler(routerCfg.Pool))
	mux.HandleFunc("/api/v1", APIv1Handler)

	// Handlers initialization
	m := mailer.New(routerCfg.Config.SMTP)
	mw := NewRouteMiddlewares(routerCfg.Config)

	AttendanceRoutes(mux, routerCfg, mw)
	AuthRoutes(mux, routerCfg, m, mw)
	BeneficiaryCategoryRoutes(mux, routerCfg, mw)
	DivisionRoutes(mux, routerCfg, mw)
	DonationRoutes(mux, routerCfg, mw)
	FoodItemRoutes(mux, routerCfg, mw)
	HeroRoutes(mux, routerCfg, mw)
	InvitationRoutes(mux, routerCfg, m, mw)
	ReimbursementRoutes(mux, routerCfg, mw)
	SponsorRoutes(mux, routerCfg, mw)
	StaffRoutes(mux, routerCfg, mw)
	UserRoutes(mux, routerCfg, mw)
	HeroWarRoutes(mux, routerCfg, mw)
	StaffWarRoutes(mux, routerCfg, mw)

	rateLimit := routerCfg.Config.AppConfig.RateLimit
	corsMiddleware := middleware.CORSWithConfig(routerCfg.Config.AppConfig.CORSOrigins, routerCfg.Config.AppConfig.CORSMaxAge)

	// RequestID and Logger wrap RateLimit so that 429 rejections are assigned ref_id and logged in slog
	return corsMiddleware(middleware.SecurityHeaders(middleware.RequestID(middleware.Logger(middleware.RateLimit(rateLimit)(mux)))))
}

func HealthCheckHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		db := database.CheckHealth(r.Context(), pool)
		if db.Status != "healthy" {
			response.ErrorWithRequest(w, r, http.StatusServiceUnavailable, "DB_UNHEALTHY", "Database is unhealthy", db)
			return
		}

		response.JSON(w, http.StatusOK, map[string]any{
			"status":   "healthy",
			"api":      "healthy",
			"database": db,
		})
	}
}

func APIv1Handler(w http.ResponseWriter, r *http.Request) {
	response.JSON(w, http.StatusOK, map[string]string{
		"message": "Berbagi Bites Jogja API v1",
		"version": "0.10.0",
	})
}
