package httpadapter

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"

	"dex-auth/internal/domain"
	"dex-auth/internal/service"
)

// Server adapts HTTP OIDC/OAuth2 endpoints to AuthService use cases.
type Server struct {
	svc        *service.AuthService
	issuerName string
	mux        *http.ServeMux

	reqTotal      atomic.Int64
	tokenIssued   atomic.Int64
	tokenErrors   atomic.Int64
	tokensRevoked atomic.Int64
}

// NewServer registers all OIDC/OAuth2 routes on a Go 1.22+ ServeMux.
func NewServer(svc *service.AuthService, issuerName string) *Server {
	if issuerName == "" {
		issuerName = "Aegis Auth"
	}
	s := &Server{
		svc:        svc,
		issuerName: issuerName,
		mux:        http.NewServeMux(),
	}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.reqTotal.Add(1)
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /.well-known/openid-configuration", s.handleDiscovery)
	s.mux.HandleFunc("GET /keys", s.handleJWKS)
	s.mux.HandleFunc("GET /auth", s.handleAuth)
	s.mux.HandleFunc("GET /auth/{connector_id}", s.handleConnectorLoginGet)
	s.mux.HandleFunc("POST /auth/{connector_id}", s.handleConnectorLoginPost)
	s.mux.HandleFunc("GET /callback", s.handleCallback)
	s.mux.HandleFunc("GET /approval", s.handleApprovalGet)
	s.mux.HandleFunc("POST /approval", s.handleApprovalPost)
	s.mux.HandleFunc("POST /token", s.handleToken)
	s.mux.HandleFunc("GET /userinfo", s.handleUserInfo)
	// RFC 7009 Revocation, RFC 7662 Introspection & Logout
	s.mux.HandleFunc("POST /revoke", s.handleRevoke)
	s.mux.HandleFunc("POST /introspect", s.handleIntrospect)
	s.mux.HandleFunc("POST /logout", s.handleLogout)
	// Inbound Auth Verification Webhook (Nginx auth_request / Traefik ForwardAuth / App-to-App)
	s.mux.HandleFunc("GET /webhook/verify", s.handleWebhookVerify)
	s.mux.HandleFunc("POST /webhook/verify", s.handleWebhookVerify)
	// RFC 8628 Device Flow
	s.mux.HandleFunc("POST /device/code", s.handleDeviceCode)
	s.mux.HandleFunc("GET /device", s.handleDeviceGet)
	s.mux.HandleFunc("POST /device", s.handleDevicePost)
	s.mux.HandleFunc("GET /device/callback", s.handleDeviceCallback)
	// Health & Prometheus Telemetry
	s.mux.HandleFunc("GET /healthz", s.handleHealthz)
	s.mux.HandleFunc("GET /healthz/live", s.handleHealthz)
	s.mux.HandleFunc("GET /healthz/ready", s.handleReadyz)
	s.mux.HandleFunc("GET /metrics", s.handleMetrics)
}

func (s *Server) handleDiscovery(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Discovery())
}

func (s *Server) handleJWKS(w http.ResponseWriter, r *http.Request) {
	jwks, err := s.svc.JWKS(r.Context())
	if err != nil {
		writeOAuthJSONError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, jwks)
}

func (s *Server) handleAuth(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	req, err := s.svc.StartAuth(r.Context(), service.StartAuthInput{
		ClientID:            q.Get("client_id"),
		RedirectURI:         q.Get("redirect_uri"),
		ResponseType:        q.Get("response_type"),
		Scope:               q.Get("scope"),
		State:               q.Get("state"),
		Nonce:               q.Get("nonce"),
		ConnectorID:         q.Get("connector_id"),
		Prompt:              q.Get("prompt"),
		CodeChallenge:       q.Get("code_challenge"),
		CodeChallengeMethod: q.Get("code_challenge_method"),
	})
	if err != nil {
		// Never redirect errors back to an unverified redirect_uri (prevents Open Redirect).
		s.renderErrorPage(w, err)
		return
	}

	if req.ConnectorID != "" {
		http.Redirect(w, r, "/auth/"+req.ConnectorID+"?req="+req.ID, http.StatusFound)
		return
	}

	connectors := s.svc.ListConnectors()
	if len(connectors) == 0 {
		s.renderErrorPage(w, domain.NewOAuthError(http.StatusInternalServerError, domain.ErrCodeServerError, "no identity connectors configured"))
		return
	}
	if len(connectors) == 1 {
		http.Redirect(w, r, "/auth/"+connectors[0].ID+"?req="+req.ID, http.StatusFound)
		return
	}

	s.renderTemplate(w, http.StatusOK, "login_chooser", map[string]any{
		"IssuerName": s.issuerName,
		"ReqID":      req.ID,
		"Connectors": connectors,
	})
}

func (s *Server) handleConnectorLoginGet(w http.ResponseWriter, r *http.Request) {
	connID := r.PathValue("connector_id")
	reqID := r.URL.Query().Get("req")
	if reqID == "" {
		s.renderErrorPage(w, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "missing req parameter"))
		return
	}

	conn, ok := s.svc.GetConnector(connID)
	if !ok {
		s.renderErrorPage(w, domain.NewOAuthError(http.StatusNotFound, domain.ErrCodeInvalidRequest, "unknown connector"))
		return
	}

	switch c := conn.(type) {
	case domain.CallbackConnector:
		redirectURL, err := s.svc.StartCallbackAuth(r.Context(), reqID, connID)
		if err != nil {
			s.renderErrorPage(w, err)
			return
		}
		http.Redirect(w, r, redirectURL, http.StatusFound)
	case domain.PasswordConnector:
		if _, err := s.svc.GetAuthRequest(r.Context(), reqID); err != nil {
			s.renderErrorPage(w, err)
			return
		}
		s.renderTemplate(w, http.StatusOK, "password_login", map[string]any{
			"IssuerName":    s.issuerName,
			"ConnectorID":   c.Info().ID,
			"ConnectorName": c.Info().Name,
			"ReqID":         reqID,
			"Invalid":       false,
		})
	default:
		s.renderErrorPage(w, domain.NewOAuthError(http.StatusInternalServerError, domain.ErrCodeServerError, "unsupported connector type"))
	}
}

func (s *Server) handleConnectorLoginPost(w http.ResponseWriter, r *http.Request) {
	connID := r.PathValue("connector_id")
	reqID := r.URL.Query().Get("req")
	if err := r.ParseForm(); err != nil {
		s.renderErrorPage(w, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "invalid form body"))
		return
	}
	if reqID == "" {
		reqID = r.FormValue("req")
	}
	username := r.FormValue("login")
	password := r.FormValue("password")

	ok, err := s.svc.LoginWithPassword(r.Context(), reqID, connID, username, password)
	if err != nil {
		s.renderErrorPage(w, err)
		return
	}
	if !ok {
		conn, _ := s.svc.GetConnector(connID)
		name := connID
		if conn != nil {
			name = conn.Info().Name
		}
		s.renderTemplate(w, http.StatusUnauthorized, "password_login", map[string]any{
			"IssuerName":    s.issuerName,
			"ConnectorID":   connID,
			"ConnectorName": name,
			"ReqID":         reqID,
			"Username":      username,
			"Invalid":       true,
		})
		return
	}

	s.proceedAfterLogin(w, r, reqID)
}

func (s *Server) handleCallback(w http.ResponseWriter, r *http.Request) {
	reqID := r.URL.Query().Get("state")
	if reqID == "" {
		s.renderErrorPage(w, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "missing state in callback"))
		return
	}
	if _, err := s.svc.HandleCallback(r.Context(), reqID, r); err != nil {
		s.renderErrorPage(w, err)
		return
	}
	s.proceedAfterLogin(w, r, reqID)
}

func (s *Server) proceedAfterLogin(w http.ResponseWriter, r *http.Request, reqID string) {
	req, err := s.svc.GetAuthRequest(r.Context(), reqID)
	if err != nil {
		s.renderErrorPage(w, err)
		return
	}
	if s.svc.ShouldSkipApprovalWithContext(r.Context(), req) {
		res, err := s.svc.ApproveAuth(r.Context(), reqID, true)
		if err != nil {
			s.renderErrorPage(w, err)
			return
		}
		s.sendApprovalResult(w, r, res)
		return
	}
	http.Redirect(w, r, "/approval?req="+reqID, http.StatusSeeOther)
}

func (s *Server) handleApprovalGet(w http.ResponseWriter, r *http.Request) {
	reqID := r.URL.Query().Get("req")
	req, err := s.svc.GetAuthRequest(r.Context(), reqID)
	if err != nil {
		s.renderErrorPage(w, err)
		return
	}
	if !req.LoggedIn {
		s.renderErrorPage(w, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeAccessDenied, "user not logged in"))
		return
	}
	client, err := s.svc.GetClient(r.Context(), req.ClientID)
	if err != nil {
		s.renderErrorPage(w, err)
		return
	}
	clientName := client.Name
	if clientName == "" {
		clientName = client.ID
	}
	username := req.Claims.Email
	if username == "" {
		username = req.Claims.Username
	}
	s.renderTemplate(w, http.StatusOK, "approval", map[string]any{
		"IssuerName": s.issuerName,
		"ClientName": clientName,
		"Username":   username,
		"Scopes":     req.Scopes,
		"ReqID":      req.ID,
	})
}

func (s *Server) handleApprovalPost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.renderErrorPage(w, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "invalid form body"))
		return
	}
	reqID := r.FormValue("req")
	approved := r.FormValue("approval") == "approve"
	res, err := s.svc.ApproveAuth(r.Context(), reqID, approved)
	if err != nil {
		s.renderErrorPage(w, err)
		return
	}
	s.sendApprovalResult(w, r, res)
}

func (s *Server) sendApprovalResult(w http.ResponseWriter, r *http.Request, res service.ApprovalResult) {
	if res.IsOOB {
		s.renderTemplate(w, http.StatusOK, "oob", map[string]any{
			"IssuerName": s.issuerName,
			"Code":       res.AuthCode,
		})
		return
	}
	http.Redirect(w, r, res.RedirectURL, http.StatusSeeOther)
}

func (s *Server) handleToken(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")

	if err := r.ParseForm(); err != nil {
		writeOAuthJSONError(w, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "invalid form body"))
		return
	}

	clientID, clientSecret, hasBasic := r.BasicAuth()
	if !hasBasic {
		clientID = r.FormValue("client_id")
		clientSecret = r.FormValue("client_secret")
	}

	switch r.FormValue("grant_type") {
	case "authorization_code":
		resp, err := s.svc.ExchangeAuthCode(r.Context(), service.ExchangeCodeInput{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			Code:         r.FormValue("code"),
			RedirectURI:  r.FormValue("redirect_uri"),
			CodeVerifier: r.FormValue("code_verifier"),
		})
		if err != nil {
			s.tokenErrors.Add(1)
			writeOAuthJSONError(w, err)
			return
		}
		s.tokenIssued.Add(1)
		writeJSON(w, http.StatusOK, resp)

	case "refresh_token":
		resp, err := s.svc.RefreshTokens(r.Context(), service.RefreshInput{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RefreshToken: r.FormValue("refresh_token"),
		})
		if err != nil {
			s.tokenErrors.Add(1)
			writeOAuthJSONError(w, err)
			return
		}
		s.tokenIssued.Add(1)
		writeJSON(w, http.StatusOK, resp)

	case service.DeviceGrantType:
		resp, err := s.svc.ExchangeDeviceCode(r.Context(), clientID, clientSecret, r.FormValue("device_code"))
		if err != nil {
			s.tokenErrors.Add(1)
			writeOAuthJSONError(w, err)
			return
		}
		s.tokenIssued.Add(1)
		writeJSON(w, http.StatusOK, resp)

	case service.PasswordGrantType:
		resp, err := s.svc.PasswordGrant(r.Context(), service.PasswordGrantInput{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			Username:     r.FormValue("username"),
			Password:     r.FormValue("password"),
			Scope:        r.FormValue("scope"),
		})
		if err != nil {
			s.tokenErrors.Add(1)
			writeOAuthJSONError(w, err)
			return
		}
		s.tokenIssued.Add(1)
		writeJSON(w, http.StatusOK, resp)

	case service.TokenExchangeGrantType:
		resp, err := s.svc.TokenExchange(r.Context(), service.TokenExchangeInput{
			ClientID:         clientID,
			ClientSecret:     clientSecret,
			SubjectToken:     r.FormValue("subject_token"),
			SubjectTokenType: r.FormValue("subject_token_type"),
			Audience:         r.FormValue("audience"),
			Scope:            r.FormValue("scope"),
		})
		if err != nil {
			s.tokenErrors.Add(1)
			writeOAuthJSONError(w, err)
			return
		}
		s.tokenIssued.Add(1)
		writeJSON(w, http.StatusOK, resp)

	default:
		s.tokenErrors.Add(1)
		writeOAuthJSONError(w, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeUnsupportedGrantType, "supported grant_types: authorization_code, refresh_token, device_code, password, token-exchange"))
	}
}

func (s *Server) handleDeviceCode(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if err := r.ParseForm(); err != nil {
		writeOAuthJSONError(w, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "invalid form body"))
		return
	}
	clientID, clientSecret, hasBasic := r.BasicAuth()
	if !hasBasic {
		clientID = r.FormValue("client_id")
		clientSecret = r.FormValue("client_secret")
	}
	resp, err := s.svc.StartDeviceAuth(r.Context(), clientID, clientSecret, r.FormValue("scope"))
	if err != nil {
		writeOAuthJSONError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleDeviceGet(w http.ResponseWriter, r *http.Request) {
	s.renderTemplate(w, http.StatusOK, "device_verify", map[string]any{
		"IssuerName": s.issuerName,
		"UserCode":   r.URL.Query().Get("user_code"),
		"Invalid":    false,
	})
}

func (s *Server) handleDevicePost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.renderErrorPage(w, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "invalid form body"))
		return
	}
	userCode := r.FormValue("user_code")
	req, err := s.svc.VerifyDeviceUserCode(r.Context(), userCode)
	if err != nil {
		s.renderTemplate(w, http.StatusBadRequest, "device_verify", map[string]any{
			"IssuerName": s.issuerName,
			"UserCode":   userCode,
			"Invalid":    true,
		})
		return
	}

	connectors := s.svc.ListConnectors()
	if len(connectors) == 1 {
		http.Redirect(w, r, "/auth/"+connectors[0].ID+"?req="+req.ID, http.StatusFound)
		return
	}
	s.renderTemplate(w, http.StatusOK, "login_chooser", map[string]any{
		"IssuerName": s.issuerName,
		"ReqID":      req.ID,
		"Connectors": connectors,
	})
}

func (s *Server) handleDeviceCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	userCode := q.Get("state")
	if errParam := q.Get("error"); errParam != "" {
		_ = s.svc.DenyDeviceAuth(r.Context(), userCode)
		s.renderErrorPage(w, domain.NewOAuthError(http.StatusBadRequest, errParam, q.Get("error_description")))
		return
	}
	if err := s.svc.CompleteDeviceAuth(r.Context(), userCode, q.Get("code")); err != nil {
		s.renderErrorPage(w, err)
		return
	}
	s.renderTemplate(w, http.StatusOK, "device_success", map[string]any{
		"IssuerName": s.issuerName,
	})
}

func (s *Server) handleMetrics(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = fmt.Fprintf(w,
		"# HELP dex_http_requests_total Total HTTP requests handled by Dex Auth.\n"+
			"# TYPE dex_http_requests_total counter\n"+
			"dex_http_requests_total %d\n"+
			"# HELP dex_tokens_issued_total Total OAuth2/OIDC token responses issued.\n"+
			"# TYPE dex_tokens_issued_total counter\n"+
			"dex_tokens_issued_total %d\n"+
			"# HELP dex_token_errors_total Total OAuth2/OIDC token endpoint errors.\n"+
			"# TYPE dex_token_errors_total counter\n"+
			"dex_token_errors_total %d\n"+
			"# HELP dex_tokens_revoked_total Total token revocations and logouts.\n"+
			"# TYPE dex_tokens_revoked_total counter\n"+
			"dex_tokens_revoked_total %d\n",
		s.reqTotal.Load(),
		s.tokenIssued.Load(),
		s.tokenErrors.Load(),
		s.tokensRevoked.Load(),
	)
}

func (s *Server) handleUserInfo(w http.ResponseWriter, r *http.Request) {
	authHeader := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if !strings.HasPrefix(authHeader, prefix) {
		writeOAuthJSONError(w, domain.NewOAuthError(http.StatusUnauthorized, domain.ErrCodeInvalidRequest, "missing bearer token"))
		return
	}
	token := strings.TrimSpace(strings.TrimPrefix(authHeader, prefix))
	claims, err := s.svc.UserInfo(r.Context(), token)
	if err != nil {
		writeOAuthJSONError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, claims)
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.ReadyCheck(r.Context()); err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("not ready: " + err.Error()))
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ready"))
}

// handleRevoke implements RFC 7009 OAuth 2.0 Token Revocation (POST /revoke).
func (s *Server) handleRevoke(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if err := r.ParseForm(); err != nil {
		writeOAuthJSONError(w, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "invalid form body"))
		return
	}
	clientID, clientSecret, hasBasic := r.BasicAuth()
	if !hasBasic {
		clientID = r.FormValue("client_id")
		clientSecret = r.FormValue("client_secret")
	}
	err := s.svc.RevokeToken(r.Context(), clientID, clientSecret, r.FormValue("token"), r.FormValue("token_type_hint"))
	if err != nil {
		writeOAuthJSONError(w, err)
		return
	}
	s.tokensRevoked.Add(1)
	w.WriteHeader(http.StatusOK)
}

// handleIntrospect implements RFC 7662 OAuth 2.0 Token Introspection (POST /introspect).
func (s *Server) handleIntrospect(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if err := r.ParseForm(); err != nil {
		writeOAuthJSONError(w, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "invalid form body"))
		return
	}
	clientID, clientSecret, hasBasic := r.BasicAuth()
	if !hasBasic {
		clientID = r.FormValue("client_id")
		clientSecret = r.FormValue("client_secret")
	}
	resp, err := s.svc.IntrospectToken(r.Context(), clientID, clientSecret, r.FormValue("token"))
	if err != nil {
		writeOAuthJSONError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleLogout revokes the caller's Bearer JWT, or all user sessions when all_devices=true.
func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	authHeader := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if !strings.HasPrefix(authHeader, prefix) {
		writeOAuthJSONError(w, domain.NewOAuthError(http.StatusUnauthorized, domain.ErrCodeInvalidRequest, "missing bearer token"))
		return
	}
	token := strings.TrimSpace(strings.TrimPrefix(authHeader, prefix))
	allDevices := r.URL.Query().Get("all_devices") == "true" || r.FormValue("all_devices") == "true"
	if err := s.svc.Logout(r.Context(), token, allDevices); err != nil {
		writeOAuthJSONError(w, err)
		return
	}
	s.tokensRevoked.Add(1)
	writeJSON(w, http.StatusOK, map[string]any{"status": "logged_out", "all_devices": allDevices})
}

// handleWebhookVerify is an inbound authentication & authorization webhook
// compatible with Nginx auth_request, Traefik ForwardAuth, Kong, and direct app-to-app calls.
func (s *Server) handleWebhookVerify(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")

	var bodyReq struct {
		Token              string `json:"token"`
		RequiredPermission string `json:"required_permission"`
		RequiredScope      string `json:"required_scope"`
		RequiredAudience   string `json:"required_audience"`
	}
	if r.Method == http.MethodPost && strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		_ = json.NewDecoder(r.Body).Decode(&bodyReq)
	}

	token := bodyReq.Token
	if token == "" {
		const prefix = "Bearer "
		if hdr := r.Header.Get("Authorization"); strings.HasPrefix(hdr, prefix) {
			token = strings.TrimSpace(strings.TrimPrefix(hdr, prefix))
		}
	}
	if token == "" {
		writeOAuthJSONError(w, domain.NewOAuthError(http.StatusUnauthorized, domain.ErrCodeInvalidRequest, "missing bearer token"))
		return
	}

	claims, err := s.svc.VerifyActiveJWT(r.Context(), token)
	if err != nil {
		writeOAuthJSONError(w, domain.NewOAuthError(http.StatusUnauthorized, domain.ErrCodeInvalidGrant, err.Error()))
		return
	}

	reqPerm := firstNonEmpty(bodyReq.RequiredPermission, r.URL.Query().Get("required_permission"), r.Header.Get("X-Required-Permission"))
	reqScope := firstNonEmpty(bodyReq.RequiredScope, r.URL.Query().Get("required_scope"), r.Header.Get("X-Required-Scope"))
	reqAud := firstNonEmpty(bodyReq.RequiredAudience, r.URL.Query().Get("required_audience"), r.Header.Get("X-Required-Audience"))

	perms := extractStringSlice(claims["permissions"])
	groups := extractStringSlice(claims["groups"])
	scopeStr, _ := claims["scope"].(string)

	if reqAud != "" && !claimAudContains(claims["aud"], reqAud) {
		writeOAuthJSONError(w, domain.NewOAuthError(http.StatusForbidden, domain.ErrCodeAccessDenied, "token audience does not include "+reqAud))
		return
	}
	if reqScope != "" && !stringFieldsContain(scopeStr, reqScope) {
		writeOAuthJSONError(w, domain.NewOAuthError(http.StatusForbidden, domain.ErrCodeInvalidScope, "missing required scope: "+reqScope))
		return
	}
	if reqPerm != "" && !sliceContains(perms, reqPerm) {
		writeOAuthJSONError(w, domain.NewOAuthError(http.StatusForbidden, domain.ErrCodeAccessDenied, "missing required permission: "+reqPerm))
		return
	}

	sub, _ := claims["sub"].(string)
	uid, _ := claims["uid"].(string)
	email, _ := claims["email"].(string)
	clientID, _ := claims["client_id"].(string)

	// Set standard ForwardAuth headers for reverse proxies (Nginx/Traefik/Envoy).
	w.Header().Set("X-Auth-Subject", sub)
	w.Header().Set("X-Auth-User-ID", uid)
	w.Header().Set("X-Auth-Email", email)
	w.Header().Set("X-Auth-Client-ID", clientID)
	if len(groups) > 0 {
		w.Header().Set("X-Auth-Groups", strings.Join(groups, ","))
	}
	if len(perms) > 0 {
		w.Header().Set("X-Auth-Permissions", strings.Join(perms, ","))
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"sub":           sub,
		"user_id":       uid,
		"email":         email,
		"client_id":     clientID,
		"scope":         scopeStr,
		"groups":        groups,
		"permissions":   perms,
	})
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func extractStringSlice(raw any) []string {
	arr, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func sliceContains(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func stringFieldsContain(spaceSeparated, target string) bool {
	for _, f := range strings.Fields(spaceSeparated) {
		if f == target {
			return true
		}
	}
	return false
}

func claimAudContains(aud any, target string) bool {
	switch v := aud.(type) {
	case string:
		return v == target
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s == target {
				return true
			}
		}
	}
	return false
}

// --- response helpers ---

func (s *Server) renderTemplate(w http.ResponseWriter, status int, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = pageTemplates.ExecuteTemplate(w, name, data)
}

func (s *Server) renderErrorPage(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	code := domain.ErrCodeServerError
	desc := err.Error()

	var oauthErr *domain.OAuthError
	if errors.As(err, &oauthErr) {
		status = oauthErr.HTTPStatus
		code = oauthErr.Code
		desc = oauthErr.Description
	}
	s.renderTemplate(w, status, "error", map[string]any{
		"IssuerName":  s.issuerName,
		"Code":        code,
		"Description": desc,
	})
}

func writeOAuthJSONError(w http.ResponseWriter, err error) {
	var oauthErr *domain.OAuthError
	if errors.As(err, &oauthErr) {
		writeJSON(w, oauthErr.HTTPStatus, oauthErr)
		return
	}
	writeJSON(w, http.StatusInternalServerError, domain.NewOAuthError(http.StatusInternalServerError, domain.ErrCodeServerError, err.Error()))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
