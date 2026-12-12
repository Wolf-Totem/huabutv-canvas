package mcpserver

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
)

type Server struct {
	cfg           Config
	store         *Store
	bridge        *BridgeClient
	limiter       *rpmLimiter
	budgetLocksMu sync.Mutex
	budgetLocks   map[string]*sync.Mutex
	mux           *http.ServeMux
	now           func() time.Time
}

func (s *Server) lockTokenBudget(tokenID string) func() {
	s.budgetLocksMu.Lock()
	if s.budgetLocks == nil {
		s.budgetLocks = make(map[string]*sync.Mutex)
	}
	mu := s.budgetLocks[tokenID]
	if mu == nil {
		mu = &sync.Mutex{}
		s.budgetLocks[tokenID] = mu
	}
	s.budgetLocksMu.Unlock()
	mu.Lock()
	return mu.Unlock
}

func NewServer(cfg Config, store *Store, bridge *BridgeClient) *Server {
	s := &Server{
		cfg:     cfg,
		store:   store,
		bridge:  bridge,
		limiter: newRPMLimiter(),
		mux:     http.NewServeMux(),
		now:     func() time.Time { return time.Now().UTC() },
	}
	s.registerRoutes()
	return s
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": mcpServerName})
	})

	// MCP Streamable HTTP endpoint.
	s.mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			s.handleMCPPost(w, r)
		case http.MethodGet:
			s.handleMCPGet(w, r)
		case http.MethodOptions:
			w.WriteHeader(http.StatusNoContent)
		default:
			w.Header().Set("Allow", "POST")
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})

	// OAuth 2.1 discovery & dynamic registration & consent flow.
	s.mux.HandleFunc("/.well-known/oauth-protected-resource", s.handleWellKnownProtectedResource)
	s.mux.HandleFunc("/.well-known/oauth-authorization-server", s.handleWellKnownAuthorizationServer)
	s.mux.HandleFunc("/oauth/register", s.handleOAuthRegister)
	s.mux.HandleFunc("/oauth/authorize", s.handleOAuthAuthorize)
	s.mux.HandleFunc("/oauth/token", s.handleOAuthToken)

	// Browser SSO handoff with main huabu.app site.
	s.mux.HandleFunc("/auth/login", s.handleAuthLogin)
	s.mux.HandleFunc("/auth/callback", s.handleAuthCallback)
	s.mux.HandleFunc("/auth/logout", s.handleAuthLogout)

	// Internal-only portal proxy endpoints for embedded main-site UI (huabu.app/mcp).
	s.mux.HandleFunc("/internal/portal/me", s.handleInternalPortalMe)
	s.mux.HandleFunc("/internal/portal/tokens", s.handleInternalPortalTokens)
	s.mux.HandleFunc("/internal/portal/tokens/", s.handleInternalPortalTokenByID)

	// Built-in Chinese self-service portal (browser root redirects to huabu.app/mcp).
	s.mux.HandleFunc("/portal-api/me", s.handlePortalMe)
	s.mux.HandleFunc("/portal-api/tokens", s.handlePortalTokens)
	s.mux.HandleFunc("/portal-api/tokens/", s.handlePortalTokenByID)
	s.mux.HandleFunc("/", s.handlePortalIndex)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if strings.HasPrefix(r.URL.Path, "/.well-known/") || r.URL.Path == "/mcp" || strings.HasPrefix(r.URL.Path, "/oauth/") {
		w.Header().Set("X-Frame-Options", "DENY")
	}
	s.mux.ServeHTTP(w, r)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
