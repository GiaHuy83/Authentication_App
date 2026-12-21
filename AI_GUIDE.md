# AI Agent Integration Guide (`AI_GUIDE.md`)

> **Purpose**: Feed this file directly to any AI coding assistant (Antigravity, Cursor, Claude Code, GitHub Copilot, ChatGPT) when integrating a frontend, backend, mobile app, CLI, or API Gateway with this **OIDC / OAuth 2.0 Identity Provider**.

---

## 1. Base URLs & Quick Discovery

Replace `{{AUTH_URL}}` with your deployed URL (e.g. `https://your-app.onrender.com` or `http://127.0.0.1:5556`).

- **OIDC Discovery**: `GET {{AUTH_URL}}/.well-known/openid-configuration`
- **JWKS Public Keys (RS256)**: `GET {{AUTH_URL}}/keys`
- **Developer Console & Playground**: `GET {{AUTH_URL}}/console`
- **Health (Liveness / Readiness)**: `GET {{AUTH_URL}}/healthz/live`, `GET {{AUTH_URL}}/healthz/ready`

---

## 2. Standard OIDC / OAuth 2.0 Endpoints (Public)

| Endpoint | Method | Purpose |
|---|---|---|
| `/auth` | `GET` | Start Authorization Code Flow (+ PKCE `S256`) |
| `/token` | `POST` | Exchange `authorization_code`, `refresh_token`, `device_code`, `password` (ROPC), or `token-exchange` (RFC 8693) |
| `/userinfo` | `GET` | Fetch user claims using `Authorization: Bearer <access_token>` |
| `/revoke` | `POST` | RFC 7009 — revoke `access_token` (Redis JWT `jti` blacklist) or `refresh_token` |
| `/introspect` | `POST` | RFC 7662 — check token active status (`{"active": true/false, "permissions": [...]}`) |
| `/logout` | `POST` | Self-service logout (`?all_devices=true` triggers global logout across all devices) |
| `/device/code` | `POST` | RFC 8628 — start Device Authorization Flow for CLI / TV / IoT |
| `/device` | `GET/POST` | Browser UI for entering device `user_code` |
| `/webhook/verify` | `GET/POST` | **Inbound Auth Verification Webhook** (Nginx `auth_request`, Traefik `ForwardAuth`, or backend-to-backend) |

---

## 3. How to Integrate Any App (Instructions for AI Agents)

### A. Web App / SPA / Mobile (OIDC Authorization Code + PKCE S256)
1. Register a Client in `/console` (or via Admin API `POST /api/v2/clients`) with your callback URL (e.g. `https://myapp.com/auth/callback`).
2. Redirect user to:
   ```text
   {{AUTH_URL}}/auth?client_id=<CLIENT_ID>&redirect_uri=<CALLBACK_URL>&response_type=code&scope=openid+email+profile+groups+offline_access&state=<RANDOM>&code_challenge=<S256_HASH>&code_challenge_method=S256
   ```
3. On callback (`?code=...&state=...`), call `POST {{AUTH_URL}}/token` (`application/x-www-form-urlencoded`):
   - `grant_type=authorization_code`
   - `client_id=<CLIENT_ID>` (and `client_secret=<SECRET>` if Confidential client)
   - `code=<CODE>`
   - `redirect_uri=<CALLBACK_URL>`
   - `code_verifier=<VERIFIER>`
4. Response contains: `access_token` (RS256 JWT), `id_token` (RS256 JWT), `refresh_token` (if `offline_access` requested), `expires_in`.
5. **Verify JWTs** using `GET {{AUTH_URL}}/keys` (RS256). Always check `iss`, `aud`, `exp`. For real-time revocation checks (Redis blacklist / global logout), call `POST /introspect` or `GET|POST /webhook/verify`.

### B. Protecting Backend APIs via Inbound Auth Webhook (`/webhook/verify`)
Any backend service, Nginx (`auth_request`), or Traefik (`ForwardAuth`) can delegate authentication + RBAC permission checks to this Auth App:

```http
POST {{AUTH_URL}}/webhook/verify
Content-Type: application/json

{
  "token": "<ACCESS_TOKEN>",
  "required_permission": "orders:write",
  "required_scope": "openid",
  "required_audience": "orders-api"
}
```
*(Or `GET {{AUTH_URL}}/webhook/verify?required_permission=orders:write` with header `Authorization: Bearer <ACCESS_TOKEN>`.)*

- **`200 OK`**: Token is valid, NOT blacklisted in Redis, NOT globally logged out, and holds `required_permission`.
  - Response Headers: `X-Auth-User-ID`, `X-Auth-Email`, `X-Auth-Subject`, `X-Auth-Client-ID`, `X-Auth-Groups`, `X-Auth-Permissions`.
  - Response JSON: `{"authenticated": true, "user_id": "...", "email": "...", "groups": [...], "permissions": [...]}`.
- **`401 Unauthorized`**: Invalid, expired, or revoked token.
- **`403 Forbidden`**: Valid token, but missing required permission / scope / audience.

### C. Service-to-Service Token Exchange (RFC 8693)
When Service A (`gateway-service`) calls Service B (`billing-service`) on behalf of a user:
1. Ensure `gateway-service` has `"urn:ietf:params:oauth:grant-type:token-exchange"` in `allowed_grant_types`.
2. Ensure `billing-service` lists `"gateway-service"` in `trusted_peers`.
3. Call `POST {{AUTH_URL}}/token`:
   ```text
   grant_type=urn:ietf:params:oauth:grant-type:token-exchange
   &client_id=gateway-service
   &client_secret=<SECRET>
   &subject_token=<USER_ACCESS_TOKEN>
   &audience=billing-service
   &scope=openid+billing:read
   ```
4. Returns a new delegated JWT with `aud: "billing-service"`, `act: {"sub": "gateway-service"}`, and `permissions` resolved from `billing-service.permissions`.

### D. Receiving Outbound Auth Webhooks (HMAC-SHA256 Signed)
Register your app's webhook receiver via config (`webhooks`) or `POST /console/api/webhooks`:
```json
{
  "id": "my-backend",
  "url": "https://my-backend.com/webhooks/auth",
  "secret": "whsec_your_shared_secret",
  "events": ["auth.login.success", "token.issued", "token.revoked", "session.global_logout"]
}
```
Every outbound `POST` includes headers:
- `X-Auth-Event`: event type (e.g. `session.global_logout`)
- `X-Auth-Delivery`: unique delivery ID
- `X-Auth-Timestamp`: Unix timestamp (seconds)
- `X-Auth-Signature`: `sha256=<hex(HMAC-SHA256(secret, "<timestamp>.<raw_body>"))>`

**Verification rule for receiving apps**: Compute `HMAC-SHA256(secret, X-Auth-Timestamp + "." + rawBody)` and compare in constant time against `X-Auth-Signature` (reject timestamps older than 5 minutes to prevent replay).

---

## 4. Admin Management API & gRPC (mTLS)

- **HTTP Admin API**: `/console/api/*` (public port) or `:5557/api/v2/*` (internal port), protected by `Authorization: Bearer <ADMIN_TOKEN>`.
  - Clients (with per-service `allowed_grant_types`, `allowed_scopes`, `permissions`): `GET/POST /clients`, `GET/PUT/DELETE /clients/{id}`
  - Local Users: `GET/POST /passwords`, `PUT/DELETE /passwords/{email}`, `POST /passwords/verify`
  - Sessions & Revocation: `GET /refresh-tokens`, `DELETE /refresh-tokens/{id}`, `POST /users/{user_id}/revoke-all`, `POST /tokens/blacklist`
  - Webhooks: `GET/POST /webhooks`, `DELETE /webhooks/{id}`
- **gRPC + mTLS**: Enable `grpc.addr` + `tls_cert` + `tls_key` + `tls_client_ca` in config. Serves `/api.Dex/*` (`api/v2/api.proto`) over HTTP/2 with `application/grpc+json` 5-byte framing and `tls.RequireAndVerifyClientCert`.

---

## 5. Remote MCP Server for AI Agents (`/mcp` on Render — Zero Local Build!)

Connect any AI IDE (Antigravity / Cursor / Claude Code / VS Code) directly to the deployed Remote Streamable HTTP MCP endpoint — **no local binary or Go install required**:

```json
{
  "mcpServers": {
    "aegis-auth": {
      "url": "https://authentication-app-2grm.onrender.com/mcp",
      "headers": {
        "Authorization": "Bearer <YOUR_ADMIN_TOKEN>"
      }
    }
  }
}
```
*(Optional stdio mode is also available via `go build -o aegis-mcp.exe ./cmd/mcp`.)*
Available MCP tools: `get_oidc_discovery`, `setup_app_client`, `list_clients`, `delete_client`, `create_local_user`, `configure_connector`, `register_webhook`, `verify_token`, `generate_integration_snippet`, plus resource `aegis://ai-guide`.

---

## 6. Ready-to-Use Prompt Template for AI Assistants

Copy and paste this into another project's AI assistant:
> *"Integrate authentication with my OIDC Auth Server at `{{AUTH_URL}}`. Read `AI_GUIDE.md` for all endpoints. Use Authorization Code Flow with PKCE `S256`, verify access tokens via `{{AUTH_URL}}/webhook/verify` (checking `required_permission`), and handle `session.global_logout` webhooks signed with `X-Auth-Signature` (HMAC-SHA256)."*
