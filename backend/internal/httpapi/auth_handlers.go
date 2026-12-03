package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/theotheo95/binderdex/internal/auth"
	"github.com/theotheo95/binderdex/internal/store"
)

const (
	codeTTL         = 10 * time.Minute
	maxCodeAttempts = 5
	msgCodeExpired  = "This code has expired or been tried too many times. Ask for a new one."
	msgWrongCode    = "That code isn't right. Check the email and try again."
)

type codeRequest struct {
	Email string `json:"email"`
}

type codeVerification struct {
	Email string `json:"email"`
	Code  string `json:"code"`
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

// requestCode emails a one-time sign-in code. The same flow signs up new
// addresses, so the response never depends on whether an account exists.
func (s *Server) requestCode(w http.ResponseWriter, r *http.Request) {
	var in codeRequest
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	email, ok := normalizeEmail(in.Email)
	if !ok {
		writeError(w, http.StatusBadRequest, "Enter a valid email address.")
		return
	}
	code, err := auth.NewCode()
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	_, err = s.q.SaveLoginCode(r.Context(), store.SaveLoginCodeParams{
		Email:     email,
		CodeHash:  s.codes.Hash(email, code),
		ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(codeTTL), Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusTooManyRequests, "We just sent a code to this address. Wait a minute before asking for another.")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	body := fmt.Sprintf("Your BinderDex sign-in code is:\n\n    %s\n\n"+
		"It expires in %d minutes. If you didn't ask for it, you can ignore this email.\n",
		code, int(codeTTL.Minutes()))
	if err := s.mail.Send(ctx, email, "Your BinderDex sign-in code: "+code, body); err != nil {
		s.logger.Error("send sign-in code", "err", err, "request_id", middleware.GetReqID(r.Context()))
		// Free the address so the next attempt isn't blocked by the cooldown.
		_ = s.q.DeleteLoginCode(context.WithoutCancel(r.Context()), email)
		writeError(w, http.StatusServiceUnavailable, "We couldn't send the email. Please try again in a moment.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// verifyCode exchanges an emailed code for a session, creating the account
// on first sign-in.
func (s *Server) verifyCode(w http.ResponseWriter, r *http.Request) {
	var in codeVerification
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	email, ok := normalizeEmail(in.Email)
	if !ok {
		writeError(w, http.StatusBadRequest, "Enter a valid email address.")
		return
	}
	code := strings.ReplaceAll(strings.TrimSpace(in.Code), " ", "")
	if len(code) != auth.CodeDigits || strings.Trim(code, "0123456789") != "" {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Enter the %d-digit code from the email.", auth.CodeDigits))
		return
	}

	hash, err := s.q.UseLoginCodeAttempt(r.Context(), store.UseLoginCodeAttemptParams{Email: email, MaxAttempts: maxCodeAttempts})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusUnauthorized, msgCodeExpired)
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if !s.codes.Check(email, code, hash) {
		writeError(w, http.StatusUnauthorized, msgWrongCode)
		return
	}
	if err := s.q.DeleteLoginCode(r.Context(), email); err != nil { // one use only
		s.serverError(w, r, err)
		return
	}
	user, err := s.q.UpsertUser(r.Context(), email)
	if err != nil {
		s.serverError(w, r, err)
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
