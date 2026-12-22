package admin

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"
)

type ctxKeyOperator struct{}
type ctxKeyToken struct{}

// AdminTokenStore is an isolated in-memory bearer token pool for admin operators,
// completely separate from player auth.TokenStore.
type AdminTokenStore struct {
	mu    sync.Mutex
	ttl   time.Duration
	nowFn func() time.Time
	toks  map[string]adminTokenEntry
}

type adminTokenEntry struct {
	operator  string
	expiresAt time.Time
}

// NewAdminTokenStore constructs an AdminTokenStore with the given TTL.
// If ttl <= 0, defaults to 12 hours.
func NewAdminTokenStore(ttl time.Duration) *AdminTokenStore {
	if ttl <= 0 {
		ttl = 12 * time.Hour
	}
	return &AdminTokenStore{
		ttl:   ttl,
		nowFn: time.Now,
		toks:  make(map[string]adminTokenEntry),
	}
}

// Create issues a cryptographically random 256-bit admin token for operator.
func (s *AdminTokenStore) Create(operator string) (string, time.Time) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		panic("admin: crypto/rand failed: " + err.Error())
	}
	token := hex.EncodeToString(raw[:])
	expiresAt := s.nowFn().UTC().Add(s.ttl)

	s.mu.Lock()
	s.toks[token] = adminTokenEntry{
		operator:  operator,
		expiresAt: expiresAt,
	}
	s.mu.Unlock()
	return token, expiresAt
}

// Lookup validates token and returns its operator and expiration time.
// Expired tokens are evicted lazily.
func (s *AdminTokenStore) Lookup(token string) (operator string, expiresAt time.Time, ok bool) {
	if token == "" {
		return "", time.Time{}, false
	}
	now := s.nowFn()
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, exists := s.toks[token]
	if !exists {
		return "", time.Time{}, false
	}
	if !now.Before(entry.expiresAt) {
		delete(s.toks, token)
		return "", time.Time{}, false
	}
	return entry.operator, entry.expiresAt, true
}

// Revoke removes a token immediately (idempotent).
func (s *AdminTokenStore) Revoke(token string) {
	s.mu.Lock()
	delete(s.toks, token)
	s.mu.Unlock()
}

// Len returns the number of currently unexpired tokens.
func (s *AdminTokenStore) Len() int {
	now := s.nowFn()
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for k, e := range s.toks {
		if now.Before(e.expiresAt) {
			count++
		} else {
			delete(s.toks, k)
		}
	}
	return count
}

// ---------------------------------------------------------------- Auth Handlers & Middleware

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type loginResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	Operator  string    `json:"operator"`
}

type meResponse struct {
	Operator        string `json:"operator"`
	DevDesignSync   bool   `json:"dev_design_sync"`
	DebugAPIEnabled bool   `json:"debug_api_enabled"`
	ConfigVersion   uint32 `json:"config_version"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if !decodeJSON(w, r, &req, false) {
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "username and password are required")
		return
	}
	if s.cfg.Password == "" || !constantTimeEqual(req.Username, s.cfg.Username) || !constantTimeEqual(req.Password, s.cfg.Password) {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	token, expiresAt := s.tokens.Create(s.cfg.Username)
	writeJSON(w, http.StatusOK, loginResponse{
		Token:     token,
		ExpiresAt: expiresAt,
		Operator:  s.cfg.Username,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	token := tokenFromContext(r.Context())
	if token != "" {
		s.tokens.Revoke(token)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, meResponse{
		Operator:        operatorFromContext(r.Context()),
		DevDesignSync:   s.cfg.DevDesignSync,
		DebugAPIEnabled: s.cfg.DebugAPIEnabled,
		ConfigVersion:   s.currentConfigVersion(),
	})
}

// requireAuth enforces Authorization: Bearer <token> on standard admin endpoints.
func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return s.requireAuthWithQuery(next, false)
}

// requireAuthWithQuery enforces admin bearer auth, optionally accepting ?token=<token>
// for EventSource/SSE connections that cannot set custom headers.
func (s *Server) requireAuthWithQuery(next http.HandlerFunc, allowQuery bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := extractBearerToken(r)
		if token == "" && allowQuery {
			token = strings.TrimSpace(r.URL.Query().Get("token"))
		}
		if token == "" {
			writeError(w, http.StatusUnauthorized, "missing admin token")
			return
		}
		operator, _, ok := s.tokens.Lookup(token)
		if !ok {
			writeError(w, http.StatusUnauthorized, "invalid or expired admin token")
			return
		}
		ctx := context.WithValue(r.Context(), ctxKeyOperator{}, operator)
		ctx = context.WithValue(ctx, ctxKeyToken{}, token)
		next(w, r.WithContext(ctx))
	}
}

func extractBearerToken(r *http.Request) string {
	const prefix = "Bearer "
	raw := r.Header.Get("Authorization")
	if len(raw) > len(prefix) && strings.EqualFold(raw[:len(prefix)], prefix) {
		return strings.TrimSpace(raw[len(prefix):])
	}
	return ""
}

func operatorFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKeyOperator{}).(string); ok {
		return v
	}
	return ""
}

func tokenFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKeyToken{}).(string); ok {
		return v
	}
	return ""
}

func constantTimeEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
