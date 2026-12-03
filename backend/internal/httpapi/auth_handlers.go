package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/theotheo95/binderdex/internal/auth"
	"github.com/theotheo95/binderdex/internal/store"
)

const msgWrongCredentials = "Incorrect email or password."

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type userResponse struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

type sessionResponse struct {
	Token     string       `json:"token"`
	ExpiresAt time.Time    `json:"expiresAt"`
	User      userResponse `json:"user"`
}

func normalizeEmail(raw string) (string, bool) {
	email := strings.ToLower(strings.TrimSpace(raw))
	addr, err := mail.ParseAddress(email)
	// ParseAddress also accepts "Name <a@b>"; require the bare address.
	if err != nil || addr.Address != email || len(email) > 254 {
		return "", false
	}
	return email, true
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	email, ok := normalizeEmail(in.Email)
	if !ok {
		writeError(w, http.StatusBadRequest, "Enter a valid email address.")
		return
	}
	hash, err := auth.HashPassword(in.Password)
	if errors.Is(err, auth.ErrWeakPassword) {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Password must be %d–%d characters.", auth.MinPasswordLength, auth.MaxPasswordLength))
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}

	user, err := s.q.CreateUser(r.Context(), store.CreateUserParams{Email: email, PasswordHash: hash})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique_violation
		writeError(w, http.StatusConflict, "An account with this email already exists. Try signing in instead.")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.writeSession(w, r, http.StatusCreated, user.ID, user.Email)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	email, _ := normalizeEmail(in.Email)
	user, err := s.q.GetUserByEmail(r.Context(), email)
	if errors.Is(err, pgx.ErrNoRows) {
		auth.SpendCheckTime(in.Password)
		writeError(w, http.StatusUnauthorized, msgWrongCredentials)
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if err := auth.CheckPassword(user.PasswordHash, in.Password); err != nil {
		writeError(w, http.StatusUnauthorized, msgWrongCredentials)
		return
	}
	s.writeSession(w, r, http.StatusOK, user.ID, user.Email)
}

func (s *Server) writeSession(w http.ResponseWriter, r *http.Request, status int, id pgtype.UUID, email string) {
	token, exp, err := s.tokens.Issue(id.String())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, status, sessionResponse{
		Token: token, ExpiresAt: exp, User: userResponse{ID: id.String(), Email: email},
	})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	user, err := s.q.GetUserByID(r.Context(), userID(r.Context()))
	if errors.Is(err, pgx.ErrNoRows) {
		// Token for an account that no longer exists.
		writeError(w, http.StatusUnauthorized, msgSignInRequired)
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, userResponse{ID: user.ID.String(), Email: user.Email})
}
