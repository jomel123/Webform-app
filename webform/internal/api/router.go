package api

import (
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/jomel/webform/internal/config"
	"github.com/jomel/webform/internal/ratelimit"
	"github.com/jomel/webform/internal/repository"
	"github.com/jomel/webform/internal/service"
)

var serverStartTime = time.Now()
var requestCount atomic.Uint64

func NewRouter(cfg *config.Config, store repository.Store, log *slog.Logger) http.Handler {
	audit := service.NewAuditService(store, log)
	forms := service.NewFormService(store, audit)
	limiter := ratelimit.New(cfg.Security.RateLimitRequests, cfg.Security.RateLimitWindow)
	submissions := service.NewSubmissionService(store, limiter, audit)
	h := NewHandler(forms, submissions, audit, store)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(RequestLogger(log))
	r.Use(RecoverMiddleware(log))
	r.Use(SecurityHeaders)
	r.Use(CORSMiddleware(cfg.Security.CORSAllowedOrigins))
	r.Use(MaxBodySizeMiddleware(cfg.Security.MaxRequestBodyBytes))
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestCount.Add(1)
			next.ServeHTTP(w, r)
		})
	})

	r.Get("/health", h.Health)
	r.Get("/ready", h.Ready)
	r.Get("/metrics", h.Metrics)

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(AuthMiddleware(store))
		r.Post("/forms", h.CreateForm)
		r.Get("/audit-logs", h.ListAuditLogs)
		r.Route("/forms/{formID}", func(r chi.Router) {
			r.Get("/", h.GetForm)
			r.Put("/", h.UpdateForm)
			r.Post("/publish", h.PublishForm)
			r.Get("/versions", h.ListFormVersions)
			r.Get("/submissions", h.ListSubmissions)
			r.Get("/submissions/export", h.ExportSubmissions)
		})
	})

	r.Route("/public/forms/{formID}", func(r chi.Router) {
		r.Get("/", h.GetPublicForm)
		r.Post("/submit", h.SubmitPublicForm)
	})

	return r
}
