package httpapi

import (
	"context"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/time/rate"
)

const msgSignInRequired = "Please sign in to do that."

type ctxKey int

const userIDKey ctxKey = iota

// userID returns the signed-in user, or an invalid UUID when signed out.
// An invalid pgtype.UUID is NULL in SQL, which the catalogue queries treat
// as "no collection".
func userID(ctx context.Context) pgtype.UUID {
	id, _ := ctx.Value(userIDKey).(pgtype.UUID)
	return id
}

// authenticate reads a Bearer token. ok is false when no token was sent;
// err is set when a token was sent but is not valid.
func (s *Server) authenticate(r *http.Request) (id pgtype.UUID, ok bool, err error) {
	header := r.Header.Get("Authorization")
	if header == "" {
		return id, false, nil
	}
	token, found := strings.CutPrefix(header, "Bearer ")
	if !found {
		return id, true, errInvalidAuth
	}
	sub, err := s.tokens.Verify(token)
	if err != nil {
		return id, true, err
	}
	if err := id.Scan(sub); err != nil {
		return id, true, errInvalidAuth
	}
	return id, true, nil
}

type authError string

func (e authError) Error() string { return string(e) }

const errInvalidAuth = authError("invalid authorization header")

// optionalAuth attaches the user when a valid token is sent. A bad token is
// still an error, so clients notice an expired session instead of silently
// seeing an empty collection.
func (s *Server) optionalAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, sent, err := s.authenticate(r)
		if sent && err != nil {
			writeError(w, http.StatusUnauthorized, "Your session has expired. Please sign in again.")
			return
		}
		if sent {
			r = r.WithContext(context.WithValue(r.Context(), userIDKey, id))
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, sent, err := s.authenticate(r)
		if !sent || err != nil {
			w.Header().Set("WWW-Authenticate", `Bearer realm="binderdex"`)
			writeError(w, http.StatusUnauthorized, msgSignInRequired)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userIDKey, id)))
	})
}

// ipRateLimiter allows each client IP `perWindow` requests per `window`,
// refilling continuously (token bucket).
type ipRateLimiter struct {
	mu       sync.Mutex
	limiters map[string]*visitor
	limit    rate.Limit
	burst    int
}

type visitor struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

func newIPRateLimiter(perWindow int, window time.Duration) *ipRateLimiter {
	return &ipRateLimiter{
		limiters: make(map[string]*visitor),
		limit:    rate.Limit(float64(perWindow) / window.Seconds()),
		burst:    perWindow,
	}
}

func (l *ipRateLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	// Keep memory bounded: forget clients idle for 10 minutes.
	if len(l.limiters) > 10_000 {
		for k, v := range l.limiters {
			if now.Sub(v.lastSeen) > 10*time.Minute {
				delete(l.limiters, k)
			}
		}
	}
	v, ok := l.limiters[ip]
	if !ok {
		v = &visitor{limiter: rate.NewLimiter(l.limit, l.burst)}
		l.limiters[ip] = v
	}
	v.lastSeen = now
	return v.limiter.Allow()
}

func (l *ipRateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			ip = r.RemoteAddr // middleware.RealIP may have set a bare IP
		}
		if !l.allow(ip) {
			w.Header().Set("Retry-After", "60")
			writeError(w, http.StatusTooManyRequests, "Too many attempts. Please wait a minute and try again.")
			return
		}
		next.ServeHTTP(w, r)
	})
}
