// Package httpapi exposes the REST API.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/theotheo95/binderdex/internal/auth"
	"github.com/theotheo95/binderdex/internal/mail"
	"github.com/theotheo95/binderdex/internal/store"
)

// Querier is the subset of store.Queries the handlers need; tests can fake it.
type Querier interface {
	ListSets(ctx context.Context, userID pgtype.UUID) ([]store.ListSetsRow, error)
	GetSet(ctx context.Context, id string) (store.Set, error)
	ListSetVariants(ctx context.Context, arg store.ListSetVariantsParams) ([]store.ListSetVariantsRow, error)

	UpsertUser(ctx context.Context, email string) (store.User, error)
	GetUserByID(ctx context.Context, id pgtype.UUID) (store.User, error)
	SaveLoginCode(ctx context.Context, arg store.SaveLoginCodeParams) (string, error)
	UseLoginCodeAttempt(ctx context.Context, arg store.UseLoginCodeAttemptParams) ([]byte, error)
	DeleteLoginCode(ctx context.Context, email string) error

	UpsertCollectionItem(ctx context.Context, arg store.UpsertCollectionItemParams) (store.UpsertCollectionItemRow, error)
	DeleteCollectionItem(ctx context.Context, arg store.DeleteCollectionItemParams) error
	VariantExists(ctx context.Context, id int64) (bool, error)
}

type Server struct {
	q      Querier
	tokens *auth.Tokens
	codes  *auth.Codes
	mail   mail.Sender
	logger *slog.Logger
	ping   func(context.Context) error
	// Code requests and guesses per client IP.
	authLimiter *ipRateLimiter
}

// Deps are the Server's collaborators.
type Deps struct {
	Store  Querier
	Tokens *auth.Tokens
	Codes  *auth.Codes
	Mail   mail.Sender
	Ping   func(context.Context) error
	Logger *slog.Logger
}

func New(d Deps) *Server {
	return &Server{
		q:           d.Store,
		tokens:      d.Tokens,
		codes:       d.Codes,
		mail:        d.Mail,
		ping:        d.Ping,
		logger:      d.Logger,
		authLimiter: newIPRateLimiter(10, time.Minute),
	}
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
		r.Group(func(r chi.Router) {
			r.Use(s.authLimiter.Middleware)
			r.Post("/auth/code", s.requestCode)
			r.Post("/auth/verify", s.verifyCode)
		})

		// Catalogue routes work signed out, and add collection data when signed in.
		r.Group(func(r chi.Router) {
			r.Use(s.optionalAuth)
			r.Get("/sets", s.listSets)
			r.Get("/sets/{setID}", s.getSet)
			r.Get("/sets/{setID}/layout", s.setLayout)
			r.Get("/sets/{setID}/missing.csv", s.missingCSV)
		})

		r.Group(func(r chi.Router) {
			r.Use(s.requireAuth)
			r.Get("/me", s.me)
			r.Put("/collection/{variantID}", s.putCollectionItem)
		})
	})
	return r
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.ping(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "The database is unavailable.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		start := time.Now()
		next.ServeHTTP(ww, r)
		s.logger.Info("request",
			"method", r.Method, "path", r.URL.Path, "status", ww.Status(),
			"took", time.Since(start).Round(time.Microsecond).String(), "request_id", middleware.GetReqID(r.Context()))
	})
}

func (s *Server) serverError(w http.ResponseWriter, r *http.Request, err error) {
	s.logger.Error("request failed", "path", r.URL.Path, "err", err, "request_id", middleware.GetReqID(r.Context()))
	writeError(w, http.StatusInternalServerError, "Something went wrong on our side. Please try again.")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// requestError is a client mistake whose message is safe and readable to
// show as-is.
type requestError string

func (e requestError) Error() string { return string(e) }

// decodeJSON reads a small JSON body into dst, rejecting unknown fields.
// Errors are requestErrors worded for the person using the app.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		var typeErr *json.UnmarshalTypeError
		switch {
		case errors.As(err, &maxErr):
			return requestError("The request is too large.")
		case errors.As(err, &typeErr):
			return requestError(fmt.Sprintf("%q has the wrong type.", typeErr.Field))
		case strings.HasPrefix(err.Error(), "json: unknown field "):
			field := strings.TrimPrefix(err.Error(), "json: unknown field ")
			return requestError(fmt.Sprintf("Unknown field %s.", field))
		default:
			return requestError("The request body isn't valid JSON.")
		}
	}
	return nil
}
