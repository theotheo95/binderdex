// Package httpapi exposes the REST API.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5"

	"github.com/theotheo95/binderdex/internal/binder"
	"github.com/theotheo95/binderdex/internal/store"
)

// Querier is the subset of store.Queries the handlers need; tests can fake it.
type Querier interface {
	ListSets(ctx context.Context) ([]store.Set, error)
	GetSet(ctx context.Context, id string) (store.Set, error)
	ListSetVariants(ctx context.Context, setID string) ([]store.ListSetVariantsRow, error)
}

type Server struct {
	q      Querier
	logger *slog.Logger
	ping   func(context.Context) error
}

func New(q Querier, ping func(context.Context) error, logger *slog.Logger) *Server {
	return &Server{q: q, ping: ping, logger: logger}
}

func (s *Server) Routes(allowedOrigins []string) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, s.logRequests, middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: allowedOrigins,
		AllowedMethods: []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders: []string{"Authorization", "Content-Type"},
	}))

	r.Get("/healthz", s.health)
	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/sets", s.listSets)
		r.Get("/sets/{setID}", s.getSet)
		r.Get("/sets/{setID}/layout", s.setLayout)
	})
	return r
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.ping(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) listSets(w http.ResponseWriter, r *http.Request) {
	sets, err := s.q.ListSets(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sets": sets})
}

func (s *Server) getSet(w http.ResponseWriter, r *http.Request) {
	set, err := s.q.GetSet(r.Context(), chi.URLParam(r, "setID"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "set not found")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, set)
}

// setLayout returns the master set laid out over binder pages.
// GET /api/v1/sets/{setID}/layout?pocket=9
func (s *Server) setLayout(w http.ResponseWriter, r *http.Request) {
	pocket := 9
	if p := r.URL.Query().Get("pocket"); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil {
			writeError(w, http.StatusBadRequest, "pocket must be a number")
			return
		}
		pocket = n
	}

	rows, err := s.q.ListSetVariants(r.Context(), chi.URLParam(r, "setID"))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if len(rows) == 0 {
		writeError(w, http.StatusNotFound, "set not found or not synced yet")
		return
	}

	items := make([]binder.Item, len(rows))
	for i, row := range rows {
		items[i] = binder.Item{
			VariantID: row.VariantID,
			CardID:    row.CardID,
			LocalID:   row.LocalID,
			Name:      row.Name,
			Variant:   row.Variant,
			ImageURL:  row.ImageUrl.String,
		}
	}

	layout, err := binder.Build(items, pocket)
	if errors.Is(err, binder.ErrInvalidPocketSize) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, layout)
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		start := time.Now()
		next.ServeHTTP(ww, r)
		s.logger.Info("request",
			"method", r.Method, "path", r.URL.Path, "status", ww.Status(),
			"took", time.Since(start).Round(time.Microsecond), "request_id", middleware.GetReqID(r.Context()))
	})
}

func (s *Server) serverError(w http.ResponseWriter, r *http.Request, err error) {
	s.logger.Error("request failed", "path", r.URL.Path, "err", err, "request_id", middleware.GetReqID(r.Context()))
	writeError(w, http.StatusInternalServerError, "internal server error")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
