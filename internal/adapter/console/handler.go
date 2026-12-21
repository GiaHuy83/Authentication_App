package console

import (
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"strings"

	adminadapter "dex-auth/internal/adapter/admin"
	"dex-auth/internal/crypto"
	"dex-auth/internal/domain"
	"dex-auth/internal/service"
)

type devCtxKey struct{}

// Handler serves the Identity Console UI (/console), built-in OIDC callback (/console/callback),
// public login providers list (/console/providers), and OIDC-JWT / Admin-Token protected API (/console/api/*).
type Handler struct {
	issuerName string
	issuerURL  string
	adminToken string
	authSvc    *service.AuthService
	orgSvc     *service.OrgService
	adminAPI   http.Handler
	mux        *http.ServeMux
}

// NewHandler creates the Identity Console HTTP handler supporting both OIDC JWT login
// (Google/GitHub/etc.) and optional fallback Admin Token auth.
func NewHandler(authSvc *service.AuthService, adminSvc *service.AdminService, orgSvc *service.OrgService, issuerName, issuerURL, adminToken string) *Handler {
	if issuerName == "" {
		issuerName = "Aegis Auth"
	}
	h := &Handler{
		issuerName: issuerName,
		issuerURL:  strings.TrimRight(issuerURL, "/"),
		adminToken: adminToken,
		authSvc:    authSvc,
		orgSvc:     orgSvc,
		adminAPI:   adminadapter.NewServer(adminSvc, adminToken),
		mux:        http.NewServeMux(),
	}
	h.routes()
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

func (h *Handler) routes() {
	h.mux.HandleFunc("GET /console", h.handleConsolePage)
	h.mux.HandleFunc("GET /console/callback", h.handlePlaygroundCallback)
	h.mux.HandleFunc("GET /console/providers", h.handleProviders)

	// Developer Profile & Organization Management endpoints (authenticated via OIDC JWT or Admin Token).
	h.mux.Handle("GET /console/api/me", h.requireAuth(http.HandlerFunc(h.handleMe)))
	h.mux.Handle("GET /console/api/orgs", h.requireAuth(http.HandlerFunc(h.handleListOrgs)))
	h.mux.Handle("POST /console/api/orgs", h.requireAuth(http.HandlerFunc(h.handleCreateOrg)))
	h.mux.Handle("GET /console/api/orgs/{id}/members", h.requireAuth(http.HandlerFunc(h.handleListMembers)))
	h.mux.Handle("POST /console/api/orgs/{id}/members", h.requireAuth(http.HandlerFunc(h.handleAddMember)))
	h.mux.Handle("DELETE /console/api/orgs/{id}/members/{dev_id}", h.requireAuth(http.HandlerFunc(h.handleRemoveMember)))

	// Proxy remaining /console/api/... -> /api/v2/... (clients, connectors, passwords, sessions).
	h.mux.Handle("/console/api/", h.requireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/api/v2/" + strings.TrimPrefix(r.URL.Path, "/console/api/")
		if h.adminToken != "" {
			r2.Header = r.Header.Clone()
			r2.Header.Set("Authorization", "Bearer "+h.adminToken)
		}
		h.adminAPI.ServeHTTP(w, r2)
	})))
}

// requireAuth accepts either:
// 1. A valid RS256 OIDC JWT issued by Aegis Auth (from Google / GitHub / Local login), OR
// 2. The configured static ADMIN_TOKEN (for CLI / automation fallback).
func (h *Handler) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		const prefix = "Bearer "
		hdr := r.Header.Get("Authorization")
		if !strings.HasPrefix(hdr, prefix) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "missing bearer token"})
			return
		}
		token := strings.TrimSpace(strings.TrimPrefix(hdr, prefix))

		// 1. Static Admin Token fallback.
		if h.adminToken != "" && crypto.ConstantTimeEqual(token, h.adminToken) {
			adminDev := domain.Developer{
				ID:       "dev_admin",
				Email:    "admin@local",
				Name:     "Root Admin",
				Provider: "admin_token",
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), devCtxKey{}, adminDev)))
			return
		}

		// 2. OIDC JWT verification (Google / GitHub / OIDC login).
		if h.authSvc != nil && strings.Count(token, ".") == 2 {
			claims, err := h.authSvc.VerifyActiveJWT(r.Context(), token)
			if err == nil {
				var dev domain.Developer
				if h.orgSvc != nil {
					if synced, _, err := h.orgSvc.SyncDeveloperFromJWT(r.Context(), claims); err == nil {
						dev = synced
					}
				}
				if dev.ID == "" {
					dev.ID, _ = claims["sub"].(string)
					dev.Email, _ = claims["email"].(string)
					dev.Name, _ = claims["name"].(string)
					dev.Provider = "oidc"
				}
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), devCtxKey{}, dev)))
				return
			}
		}

		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid or revoked token"})
	})
}

func developerFromCtx(ctx context.Context) domain.Developer {
	if d, ok := ctx.Value(devCtxKey{}).(domain.Developer); ok {
		return d
	}
	return domain.Developer{}
}

func (h *Handler) handleProviders(w http.ResponseWriter, _ *http.Request) {
	var providers []domain.ConnectorInfo
	if h.authSvc != nil {
		providers = h.authSvc.ListConnectors()
	}
	writeJSON(w, http.StatusOK, map[string]any{"providers": providers})
}

func (h *Handler) handleMe(w http.ResponseWriter, r *http.Request) {
	dev := developerFromCtx(r.Context())
	var orgs []domain.Organization
	if h.orgSvc != nil && dev.ID != "" {
		orgs, _ = h.orgSvc.ListOrganizations(r.Context(), dev.ID)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"developer":     dev,
		"organizations": orgs,
	})
}

func (h *Handler) handleListOrgs(w http.ResponseWriter, r *http.Request) {
	if h.orgSvc == nil {
		writeJSON(w, http.StatusOK, map[string]any{"organizations": []any{}})
		return
	}
	dev := developerFromCtx(r.Context())
	orgs, err := h.orgSvc.ListOrganizations(r.Context(), dev.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"organizations": orgs})
}

func (h *Handler) handleCreateOrg(w http.ResponseWriter, r *http.Request) {
	if h.orgSvc == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "org store not configured"})
		return
	}
	var in struct {
		Name string `json:"name"`
		Slug string `json:"slug"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	dev := developerFromCtx(r.Context())
	org, err := h.orgSvc.CreateOrganization(r.Context(), dev, in.Name, in.Slug)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, org)
}

func (h *Handler) handleListMembers(w http.ResponseWriter, r *http.Request) {
	if h.orgSvc == nil {
		writeJSON(w, http.StatusOK, map[string]any{"members": []any{}})
		return
	}
	members, err := h.orgSvc.ListMembers(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": members})
}

func (h *Handler) handleAddMember(w http.ResponseWriter, r *http.Request) {
	if h.orgSvc == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "org store not configured"})
		return
	}
	var in struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	member, err := h.orgSvc.AddMember(r.Context(), r.PathValue("id"), in.Email, in.Role)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, member)
}

func (h *Handler) handleRemoveMember(w http.ResponseWriter, r *http.Request) {
	if h.orgSvc == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := h.orgSvc.RemoveMember(r.Context(), r.PathValue("id"), r.PathValue("dev_id")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleConsolePage(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = consoleTmpl.Execute(w, map[string]string{
		"IssuerName": h.issuerName,
		"IssuerURL":  h.issuerURL,
	})
}

func (h *Handler) handlePlaygroundCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = callbackTmpl.Execute(w, map[string]string{
		"Code":             q.Get("code"),
		"State":            q.Get("state"),
		"Error":            q.Get("error"),
		"ErrorDescription": q.Get("error_description"),
	})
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

var callbackTmpl = template.Must(template.New("cb").Parse(`<!DOCTYPE html>
<html lang="en">
<head><meta charset="utf-8"><title>OIDC Callback</title></head>
<body>
<script>
  const data = {
    code: {{.Code}},
    state: {{.State}},
    error: {{.Error}},
    error_description: {{.ErrorDescription}}
  };
  sessionStorage.setItem("aegis_pg_callback", JSON.stringify(data));
  const mode = sessionStorage.getItem("aegis_oauth_mode") || "playground";
  window.location.replace(mode === "console_login" ? "/console" : "/console#playground");
</script>
<p>Redirecting back to Identity Console...</p>
</body>
</html>`))
