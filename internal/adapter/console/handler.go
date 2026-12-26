package console

import (
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"os"
	"strings"

	adminadapter "dex-auth/internal/adapter/admin"
	"dex-auth/internal/crypto"
	"dex-auth/internal/domain"
	"dex-auth/internal/observability"
	"dex-auth/internal/service"
)

type devCtxKey struct{}

// Handler serves the Identity Console UI (/console), built-in OIDC callback (/console/callback),
// public login providers list (/console/providers), and OIDC-JWT / Admin-Token protected API (/console/api/*).
type Handler struct {
	issuerName       string
	issuerURL        string
	adminToken       string
	superAdminEmails map[string]struct{}
	storageType      string
	revocationType   string
	metrics          *observability.Metrics
	authSvc          *service.AuthService
	adminSvc         *service.AdminService
	orgSvc           *service.OrgService
	adminAPI         http.Handler
	mux              *http.ServeMux
}

// NewHandler creates the Identity Console HTTP handler supporting both OIDC JWT login
// (Google/GitHub/etc.) and optional fallback Admin Token auth.
func NewHandler(authSvc *service.AuthService, adminSvc *service.AdminService, orgSvc *service.OrgService, issuerName, issuerURL, adminToken string) *Handler {
	if issuerName == "" {
		issuerName = "Aegis Auth"
	}
	h := &Handler{
		issuerName:       issuerName,
		issuerURL:        strings.TrimRight(issuerURL, "/"),
		adminToken:       adminToken,
		superAdminEmails: make(map[string]struct{}),
		authSvc:          authSvc,
		adminSvc:         adminSvc,
		orgSvc:           orgSvc,
		adminAPI:         adminadapter.NewServer(adminSvc, adminToken),
		mux:              http.NewServeMux(),
	}
	h.routes()
	return h
}

// ConfigureMonitoring attaches Prometheus metrics, backend info, and the exclusive list of
// Super-Admin emails allowed to access the built-in Monitoring Dashboard.
func (h *Handler) ConfigureMonitoring(m *observability.Metrics, superAdminEmails []string, storageType, revocationType string) {
	h.metrics = m
	h.storageType = storageType
	h.revocationType = revocationType
	h.superAdminEmails = make(map[string]struct{}, len(superAdminEmails))
	for _, e := range superAdminEmails {
		if norm := strings.ToLower(strings.TrimSpace(e)); norm != "" {
			h.superAdminEmails[norm] = struct{}{}
		}
	}
}

func (h *Handler) isSuperAdmin(dev domain.Developer) bool {
	if dev.Provider == "admin_token" {
		return true
	}
	if dev.Email == "" {
		return false
	}
	_, ok := h.superAdminEmails[strings.ToLower(strings.TrimSpace(dev.Email))]
	return ok
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

func (h *Handler) routes() {
	h.mux.HandleFunc("GET /docs", h.handleDocsPage)
	h.mux.HandleFunc("GET /console", h.handleConsolePage)
	h.mux.HandleFunc("GET /console/callback", h.handlePlaygroundCallback)
	h.mux.HandleFunc("GET /console/providers", h.handleProviders)
	h.mux.HandleFunc("GET /console/docs", h.handleDocs)

	// Developer Profile, Organization Management & Per-Org Config endpoints.
	h.mux.Handle("GET /console/api/me", h.requireAuth(http.HandlerFunc(h.handleMe)))
	h.mux.Handle("GET /console/api/monitoring", h.requireAuth(http.HandlerFunc(h.handleMonitoring)))
	h.mux.Handle("GET /console/api/orgs", h.requireAuth(http.HandlerFunc(h.handleListOrgs)))
	h.mux.Handle("POST /console/api/orgs", h.requireAuth(http.HandlerFunc(h.handleCreateOrg)))
	h.mux.Handle("GET /console/api/orgs/{id}/members", h.requireAuth(http.HandlerFunc(h.handleListMembers)))
	h.mux.Handle("POST /console/api/orgs/{id}/members", h.requireAuth(http.HandlerFunc(h.handleAddMember)))
	h.mux.Handle("DELETE /console/api/orgs/{id}/members/{dev_id}", h.requireAuth(http.HandlerFunc(h.handleRemoveMember)))
	h.mux.Handle("GET /console/api/orgs/{id}/config", h.requireAuth(http.HandlerFunc(h.handleGetOrgConfig)))
	h.mux.Handle("PUT /console/api/orgs/{id}/config", h.requireAuth(http.HandlerFunc(h.handleSaveOrgConfig)))

	// Tenant-isolated Clients & Local Users endpoints (scoped by X-Org-ID).
	h.mux.Handle("GET /console/api/clients", h.requireAuth(http.HandlerFunc(h.handleIsolatedListClients)))
	h.mux.Handle("POST /console/api/clients", h.requireAuth(http.HandlerFunc(h.handleIsolatedCreateClient)))
	h.mux.Handle("DELETE /console/api/clients/{id}", h.requireAuth(http.HandlerFunc(h.handleIsolatedDeleteClient)))
	h.mux.Handle("GET /console/api/passwords", h.requireAuth(http.HandlerFunc(h.handleIsolatedListPasswords)))
	h.mux.Handle("POST /console/api/passwords", h.requireAuth(http.HandlerFunc(h.handleIsolatedCreatePassword)))

	// Proxy remaining /console/api/... -> /api/v2/... (connectors, sessions, version, discovery).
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
					email, _ := claims["email"].(string)
					if email != "" {
						if existing, err := h.orgSvc.GetDeveloperByEmail(r.Context(), email); err == nil {
							dev = existing
						}
					}
					if dev.ID == "" {
						if synced, _, err := h.orgSvc.SyncDeveloperFromJWT(r.Context(), claims); err == nil {
							dev = synced
						}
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

func (h *Handler) handleDocs(w http.ResponseWriter, r *http.Request) {
	fileKey := r.URL.Query().Get("file")
	target := "AI_GUIDE.md"
	title := "Implementation Guide (AI_GUIDE.md)"
	if fileKey == "mcp" {
		target = "MCP_GUIDE.md"
		title = "MCP Server Guide (MCP_GUIDE.md)"
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{
			"error": "documentation file not available on server: " + target + " (" + err.Error() + ")",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"file":    target,
		"title":   title,
		"content": string(raw),
	})
}

func (h *Handler) handleMe(w http.ResponseWriter, r *http.Request) {
	dev := developerFromCtx(r.Context())
	var orgs []domain.Organization
	if h.orgSvc != nil && dev.ID != "" {
		orgs, _ = h.orgSvc.ListOrganizations(r.Context(), dev.ID)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"developer":      dev,
		"organizations":  orgs,
		"is_super_admin": h.isSuperAdmin(dev),
	})
}

func (h *Handler) handleMonitoring(w http.ResponseWriter, r *http.Request) {
	dev := developerFromCtx(r.Context())
	if !h.isSuperAdmin(dev) {
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error": "forbidden: monitoring dashboard is restricted to super admin account",
		})
		return
	}
	var snap observability.MetricsSnapshot
	if h.metrics != nil {
		snap = h.metrics.Snapshot()
	}
	redisHealthy := true
	if h.authSvc != nil {
		if err := h.authSvc.ReadyCheck(r.Context()); err != nil {
			redisHealthy = false
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"metrics":         snap,
		"storage_type":    h.storageType,
		"revocation_type": h.revocationType,
		"redis_healthy":   redisHealthy,
		"owner_email":     dev.Email,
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

// resolveActiveOrg verifies that the authenticated developer is a member of the requested X-Org-ID.
// Root admin_token bypasses tenant filtering (returns "" = global view unless X-Org-ID is specified).
func (h *Handler) resolveActiveOrg(r *http.Request) (string, bool, error) {
	dev := developerFromCtx(r.Context())
	reqOrg := strings.TrimSpace(r.Header.Get("X-Org-ID"))
	if dev.Provider == "admin_token" {
		return reqOrg, true, nil
	}
	if h.orgSvc == nil {
		return "", false, nil
	}
	if reqOrg != "" {
		ok, _, err := h.orgSvc.VerifyMembership(r.Context(), reqOrg, dev.ID)
		if err != nil {
			return "", false, err
		}
		if !ok {
			return "", false, errors.New("forbidden: developer is not a member of organization " + reqOrg)
		}
		return reqOrg, false, nil
	}
	orgs, err := h.orgSvc.ListOrganizations(r.Context(), dev.ID)
	if err != nil || len(orgs) == 0 {
		return "", false, err
	}
	return orgs[0].ID, false, nil
}

func (h *Handler) handleGetOrgConfig(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("id")
	dev := developerFromCtx(r.Context())
	if dev.Provider != "admin_token" && h.orgSvc != nil {
		if ok, _, _ := h.orgSvc.VerifyMembership(r.Context(), orgID, dev.ID); !ok {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
			return
		}
	}
	cfg, err := h.orgSvc.GetOrgConfig(r.Context(), orgID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (h *Handler) handleSaveOrgConfig(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("id")
	dev := developerFromCtx(r.Context())
	if dev.Provider != "admin_token" && h.orgSvc != nil {
		if ok, _, _ := h.orgSvc.VerifyMembership(r.Context(), orgID, dev.ID); !ok {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
			return
		}
	}
	var cfg domain.OrgConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	cfg.OrgID = orgID
	saved, err := h.orgSvc.SaveOrgConfig(r.Context(), cfg)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func maskClientSecret(c domain.Client) domain.Client {
	if c.Secret != "" {
		if len(c.Secret) > 4 {
			c.Secret = "••••" + c.Secret[len(c.Secret)-4:]
		} else {
			c.Secret = "••••"
		}
	}
	return c
}

func (h *Handler) handleIsolatedListClients(w http.ResponseWriter, r *http.Request) {
	orgID, isRoot, err := h.resolveActiveOrg(r)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	all, err := h.adminSvc.ListClients(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	if isRoot && orgID == "" {
		masked := make([]domain.Client, len(all))
		for i, c := range all {
			masked[i] = maskClientSecret(c)
		}
		writeJSON(w, http.StatusOK, map[string]any{"clients": masked})
		return
	}
	filtered := make([]domain.Client, 0)
	for _, c := range all {
		if c.OrgID == orgID {
			filtered = append(filtered, maskClientSecret(c))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"clients": filtered})
}

func (h *Handler) handleIsolatedCreateClient(w http.ResponseWriter, r *http.Request) {
	orgID, _, err := h.resolveActiveOrg(r)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	var in domain.Client
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	in.OrgID = orgID
	created, err := h.adminSvc.CreateClient(r.Context(), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) handleIsolatedDeleteClient(w http.ResponseWriter, r *http.Request) {
	orgID, isRoot, err := h.resolveActiveOrg(r)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	id := r.PathValue("id")
	if !isRoot {
		existing, err := h.adminSvc.GetClient(r.Context(), id)
		if err != nil {
			writeErr(w, err)
			return
		}
		if existing.OrgID != orgID {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "cannot delete client owned by another organization"})
			return
		}
	}
	if err := h.adminSvc.DeleteClient(r.Context(), id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleIsolatedListPasswords(w http.ResponseWriter, r *http.Request) {
	orgID, isRoot, err := h.resolveActiveOrg(r)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	all, err := h.adminSvc.ListPasswords(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	if isRoot && orgID == "" {
		writeJSON(w, http.StatusOK, map[string]any{"passwords": all})
		return
	}
	filtered := make([]domain.Password, 0)
	for _, p := range all {
		if p.OrgID == orgID {
			filtered = append(filtered, p)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"passwords": filtered})
}

func (h *Handler) handleIsolatedCreatePassword(w http.ResponseWriter, r *http.Request) {
	orgID, _, err := h.resolveActiveOrg(r)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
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
	pw, err := h.adminSvc.CreatePasswordForOrg(r.Context(), orgID, in.Email, in.Username, in.UserID, in.Password, in.Hash)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, pw)
}

func (h *Handler) handleDocsPage(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = docsTmpl.Execute(w, map[string]string{
		"IssuerName": h.issuerName,
		"IssuerURL":  h.issuerURL,
	})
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
