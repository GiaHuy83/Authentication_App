package admin

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"dex-auth/internal/adapter/connector"
	"dex-auth/internal/adapter/webhook"
	"dex-auth/internal/crypto"
	"dex-auth/internal/domain"
	"dex-auth/internal/service"
)

// Server exposes the Dex Management API (v2) over an internal HTTP/JSON listener.
type Server struct {
	svc        *service.AdminService
	adminToken string // optional Bearer token for internal API protection
	mux        *http.ServeMux
}

// NewServer creates a Management API HTTP handler.
func NewServer(svc *service.AdminService, adminToken string) *Server {
	s := &Server{
		svc:        svc,
		adminToken: adminToken,
		mux:        http.NewServeMux(),
	}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s.adminToken != "" {
		const prefix = "Bearer "
		hdr := r.Header.Get("Authorization")
		if !strings.HasPrefix(hdr, prefix) || !crypto.ConstantTimeEqual(strings.TrimPrefix(hdr, prefix), s.adminToken) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/v2/clients", s.listClients)
	s.mux.HandleFunc("POST /api/v2/clients", s.createClient)
	s.mux.HandleFunc("GET /api/v2/clients/{id}", s.getClient)
	s.mux.HandleFunc("PUT /api/v2/clients/{id}", s.updateClient)
	s.mux.HandleFunc("DELETE /api/v2/clients/{id}", s.deleteClient)

	s.mux.HandleFunc("GET /api/v2/passwords", s.listPasswords)
	s.mux.HandleFunc("POST /api/v2/passwords", s.createPassword)
	s.mux.HandleFunc("PUT /api/v2/passwords/{email}", s.updatePassword)
	s.mux.HandleFunc("DELETE /api/v2/passwords/{email}", s.deletePassword)
	s.mux.HandleFunc("POST /api/v2/passwords/verify", s.verifyPassword)

	s.mux.HandleFunc("GET /api/v2/refresh-tokens", s.listRefreshTokens)
	s.mux.HandleFunc("DELETE /api/v2/refresh-tokens/{id}", s.revokeRefreshToken)
	s.mux.HandleFunc("POST /api/v2/users/{user_id}/revoke-all", s.revokeAllUserSessions)
	s.mux.HandleFunc("POST /api/v2/tokens/blacklist", s.blacklistJWT)

	s.mux.HandleFunc("GET /api/v2/webhooks", s.listWebhooks)
	s.mux.HandleFunc("POST /api/v2/webhooks", s.registerWebhook)
	s.mux.HandleFunc("DELETE /api/v2/webhooks/{id}", s.deleteWebhook)

	s.mux.HandleFunc("GET /api/v2/connectors", s.listConnectors)
	s.mux.HandleFunc("POST /api/v2/connectors", s.createConnector)
	s.mux.HandleFunc("DELETE /api/v2/connectors/{id}", s.deleteConnector)

	s.mux.HandleFunc("GET /api/v2/version", s.getVersion)
	s.mux.HandleFunc("GET /api/v2/discovery", s.getDiscovery)
}

func maskAdminClientSecret(c domain.Client) domain.Client {
	if c.Secret != "" {
		if len(c.Secret) > 4 {
			c.Secret = "••••" + c.Secret[len(c.Secret)-4:]
		} else {
			c.Secret = "••••"
		}
	}
	return c
}

func (s *Server) listClients(w http.ResponseWriter, r *http.Request) {
	clients, err := s.svc.ListClients(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	masked := make([]domain.Client, len(clients))
	for i, c := range clients {
		masked[i] = maskAdminClientSecret(c)
	}
	writeJSON(w, http.StatusOK, map[string]any{"clients": masked})
}

func (s *Server) createClient(w http.ResponseWriter, r *http.Request) {
	var in domain.Client
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	created, err := s.svc.CreateClient(r.Context(), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) getClient(w http.ResponseWriter, r *http.Request) {
	c, err := s.svc.GetClient(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) updateClient(w http.ResponseWriter, r *http.Request) {
	var patch domain.Client
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	updated, err := s.svc.UpdateClient(r.Context(), r.PathValue("id"), patch)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) deleteClient(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.DeleteClient(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listPasswords(w http.ResponseWriter, r *http.Request) {
	pws, err := s.svc.ListPasswords(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"passwords": pws})
}

func (s *Server) createPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Username string `json:"username"`
		UserID   string `json:"user_id"`
		Password string `json:"password"`
		Hash     string `json:"hash"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	pw, err := s.svc.CreatePassword(r.Context(), in.Email, in.Username, in.UserID, in.Password, in.Hash)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, pw)
}

func (s *Server) updatePassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	updated, err := s.svc.UpdatePassword(r.Context(), r.PathValue("email"), in.Username, in.Password)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) deletePassword(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.DeletePassword(r.Context(), r.PathValue("email")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) verifyPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	verified, err := s.svc.VerifyPassword(r.Context(), in.Email, in.Password)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"verified": verified})
}

func (s *Server) listRefreshTokens(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("user_id")
	list, err := s.svc.ListRefreshTokens(r.Context(), userID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"refresh_tokens": list})
}

func (s *Server) revokeRefreshToken(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.RevokeRefreshToken(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) revokeAllUserSessions(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("user_id")
	count, err := s.svc.RevokeAllUserSessions(r.Context(), userID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":                userID,
		"revoked_refresh_tokens": count,
		"jwt_cutoff_updated":     true,
	})
}

func (s *Server) blacklistJWT(w http.ResponseWriter, r *http.Request) {
	var in struct {
		JTI        string `json:"jti"`
		TTLSeconds int64  `json:"ttl_seconds"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	ttl := time.Duration(in.TTLSeconds) * time.Second
	if err := s.svc.BlacklistJWT(r.Context(), in.JTI, ttl); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"jti": in.JTI, "blacklisted": true})
}

func (s *Server) listWebhooks(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"webhooks": s.svc.ListWebhooks()})
}

func (s *Server) registerWebhook(w http.ResponseWriter, r *http.Request) {
	var t webhook.Target
	if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := s.svc.RegisterWebhook(t); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"status": "registered", "url": t.URL})
}

func (s *Server) deleteWebhook(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.DeleteWebhook(r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listConnectors(w http.ResponseWriter, r *http.Request) {
	list, err := s.svc.ListConnectors(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connectors": list})
}

func (s *Server) createConnector(w http.ResponseWriter, r *http.Request) {
	var spec connector.Spec
	if err := json.NewDecoder(r.Body).Decode(&spec); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	created, err := s.svc.CreateConnector(r.Context(), spec)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) deleteConnector(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.DeleteConnector(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) getVersion(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.GetVersion())
}

func (s *Server) getDiscovery(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.GetDiscovery())
}

func writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	case errors.Is(err, domain.ErrAlreadyExists):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "already exists"})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
