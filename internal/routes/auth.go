package routes

import (
	"net/http"

	"github.com/berbagibitesjogja/core-system/internal/dbgen"
	"github.com/berbagibitesjogja/core-system/internal/handler"
	"github.com/berbagibitesjogja/core-system/internal/mailer"
)

func AuthRoutes(mux *http.ServeMux, routerCfg RouterConfig, m *mailer.Mailer, mw RouteMiddlewares) {
	queries := dbgen.New(routerCfg.Pool)
	authHandler := handler.NewAuthHandler(routerCfg.Pool, routerCfg.Config)
	heroAuthHandler := handler.NewHeroAuthHandler(routerCfg.Pool, routerCfg.Config, m)
	oauthHandler := handler.NewOAuthHandler(routerCfg.Pool, routerCfg.Config, queries)

	// Public
	mux.HandleFunc("POST /api/v1/auth/register", authHandler.RegisterHandler)
	mux.HandleFunc("POST /api/v1/auth/login", authHandler.LoginHandler)
	mux.HandleFunc("POST /api/v1/auth/refresh", authHandler.RefreshTokenHandler)

	// Public Hero Verification
	mux.HandleFunc("POST /api/v1/heroes/register", heroAuthHandler.RegisterHandler)
	mux.HandleFunc("POST /api/v1/heroes/verify-email", heroAuthHandler.VerifyEmailHandler)
	mux.HandleFunc("POST /api/v1/heroes/resend-verification", heroAuthHandler.ResendVerificationHandler)

	// Google OAuth
	mux.HandleFunc("GET /api/v1/auth/google/login", oauthHandler.GoogleLoginHandler)
	mux.HandleFunc("GET /api/v1/auth/google/callback", oauthHandler.GoogleCallbackHandler)

	// Authenticated
	mux.Handle("POST /api/v1/auth/logout", mw.Auth(http.HandlerFunc(authHandler.LogoutHandler)))
}
