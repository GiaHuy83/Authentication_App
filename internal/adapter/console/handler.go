package console

import (
	"html/template"
	"net/http"
	"strings"

	adminadapter "dex-auth/internal/adapter/admin"
	"dex-auth/internal/service"
)

// Handler serves the Developer Console UI (/console), built-in OIDC Playground callback
// (/console/callback), and authenticated Console API (/console/api/*).
type Handler struct {
	issuerName string
	issuerURL  string
	adminAPI   http.Handler
	mux        *http.ServeMux
}

// NewHandler creates the Developer Console HTTP handler.
func NewHandler(adminSvc *service.AdminService, issuerName, issuerURL, adminToken string) *Handler {
	if issuerName == "" {
		issuerName = "Aegis Auth"
	}
	h := &Handler{
		issuerName: issuerName,
		issuerURL:  strings.TrimRight(issuerURL, "/"),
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
	// Rewrite /console/api/... -> /api/v2/... and delegate to adminadapter (Bearer token protected).
	h.mux.Handle("/console/api/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/api/v2/" + strings.TrimPrefix(r.URL.Path, "/console/api/")
		h.adminAPI.ServeHTTP(w, r2)
	}))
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

var callbackTmpl = template.Must(template.New("cb").Parse(`<!DOCTYPE html>
<html lang="en">
<head><meta charset="utf-8"><title>OIDC Playground Callback</title></head>
<body>
<script>
  const data = {
    code: {{.Code}},
    state: {{.State}},
    error: {{.Error}},
    error_description: {{.ErrorDescription}}
  };
  sessionStorage.setItem("aegis_pg_callback", JSON.stringify(data));
  window.location.replace("/console#playground");
</script>
<p>Redirecting back to Identity Console...</p>
</body>
</html>`))
