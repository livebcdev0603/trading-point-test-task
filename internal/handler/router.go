package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"

	"github.com/xm-companies/company-service/internal/auth"
	"github.com/xm-companies/company-service/internal/middleware"
)

type Deps struct {
	Companies *CompanyHandler
	Auth      *AuthHandler
	Health    *HealthHandler
	Tokens    *auth.TokenService
	LoggerMW  func(http.Handler) http.Handler
	RecoverMW func(http.Handler) http.Handler
}

func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(d.RecoverMW)
	r.Use(d.LoggerMW)
	r.Use(chimw.RequestID)

	r.Get("/healthz", d.Health.Live)
	r.Get("/readyz", d.Health.Ready)

	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/auth/login", d.Auth.Login)

		r.Get("/companies/{id}", d.Companies.Get)

		r.Group(func(r chi.Router) {
			r.Use(middleware.Authenticate(d.Tokens))
			r.Post("/companies", d.Companies.Create)
			r.Patch("/companies/{id}", d.Companies.Patch)
			r.Delete("/companies/{id}", d.Companies.Delete)
		})
	})

	return r
}
