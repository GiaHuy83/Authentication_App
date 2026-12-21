# Dex Auth App (Go — Pragmatic Clean Architecture)

Clean-room implementation đầy đủ của **Dex OIDC / OAuth 2.0 Identity Provider** viết bằng **Go 1.22+** (100% standard library — zero external dependencies) theo kiến trúc **Pragmatic Clean Architecture**.

## Tính năng đầy đủ đã triển khai

- **OIDC / OAuth 2.0 Core**: Discovery (`/.well-known/openid-configuration`), JWKS (`/keys`), Authorization Code Flow + PKCE (`S256`/`plain`), Single-Use AuthCode, Refresh Token Rotation (`ObsoleteToken` + `reuseInterval`), Cross-client `TrustedPeers`, `/userinfo`, chống Open Redirect.
- **Token Revocation, Introspection & Redis JWT Blacklist**:
  - `POST /revoke` (RFC 7009): thu hồi tức thì cả `access_token` / `id_token` (blacklist theo `jti` trong Redis với đúng TTL còn lại `exp - now`) lẫn `refresh_token` (xóa khỏi Storage + gỡ index trong Redis + `OfflineSession`).
  - `POST /introspect` (RFC 7662): kiểm tra token còn hiệu lực hay đã bị thu hồi (`active: true/false`).
  - `POST /logout`: người dùng tự đăng xuất thiết bị hiện tại hoặc đăng xuất toàn bộ thiết bị (`all_devices=true`).
  - **Global Logout (`POST /api/v2/users/{user_id}/revoke-all`)**: ghi `dex:user:revoked_before:<user_id>` vào Redis để vô hiệu hóa **toàn bộ JWT cũ** của user ngay lập tức, đồng thời xóa toàn bộ `RefreshToken` của user đó.
  - **Native Redis RESP2 Adapter**: kết nối Redis trực tiếp qua TCP (`AUTH`, `SELECT`, `PING`, `SET EX`, `EXISTS`, `SADD`/`SMEMBERS`/`SREM`/`DEL`) không cần thư viện ngoài, kèm fallback `memory` cho dev/test.
- **Device Authorization Grant (RFC 8628)**: `POST /device/code`, UI nhập mã `GET/POST /device`, `/device/callback`, polling trên `/token` với đầy đủ trạng thái `authorization_pending`, `slow_down`, `expired_token`, `access_denied`.
- **Mật mã & Bảo mật**: RSA-2048 `RS256` JWT signing/verification, tự động xoay khóa (Key Rotation) giữ song song khóa cũ trong `VerificationKeys`, `at_hash`, `sub` chống trùng giữa các connector, `PBKDF2-HMAC-SHA256` + constant-time compare.
- **Pluggable Storage**:
  - `memory.Store`: in-memory concurrency-safe (mặc định).
  - `sqlstore.Store`: chuẩn `database/sql` hỗ trợ **PostgreSQL (`$1`), SQLite (`?`), MySQL (`?`)** kèm auto-migration DDL và transaction.
- **Pluggable Connectors + Connector Factory (Open/Closed Principle)**:
  - `local`: Local Password DB (`PasswordConnector`).
  - `mock`: Mock Federated IdP (`CallbackConnector` + `RefreshConnector`).
  - `google`: Preset OIDC tự động discovery `https://accounts.google.com`.
  - `github`: Adapter chuyên biệt (có `User-Agent`, fallback `/user/emails` cho private email, tùy chọn `load_orgs: true` map GitHub Orgs → `groups`).
  - `facebook`: Adapter chuyên biệt cho Facebook Graph API v19.0 (`/me?fields=id,name,email`).
  - `oidc`: Connector chuẩn OIDC/OAuth2 tổng quát (Keycloak, Entra ID, Auth0, Okta, GitLab...).
  - Dễ mở rộng provider mới (Zalo, LDAP, SAML...) chỉ bằng 1 dòng `factory.Register(...)`.
- **Developer Console & OIDC Playground (`/console`, `GET /` tự redirect vào `/console`)**:
  - Mở khóa bằng `ADMIN_TOKEN` (mặc định dev: `dev-admin-token`; trên Render tự sinh ngẫu nhiên qua `render.yaml`).
  - **Overview & Endpoints**: copy nhanh mọi URL tích hợp (`Issuer`, `Discovery`, `Auth`, `Token`, `JWKS`, `UserInfo`, `Revoke`, `Introspect`, `Device`, `Logout`).
  - **OAuth2 Clients**: tạo/xóa Client, nhập `Redirect URIs`, bật `Public / PKCE`, nhận ngay `client_id` & `client_secret`.
  - **Users & Sessions**: tạo/xóa Local User, xem Refresh Token đang hoạt động, bấm **Revoke**, **Global Logout**, hoặc **Blacklist JWT `jti`** trực tiếp.
  - **OIDC Test Playground**: 1-click đăng nhập thử với PKCE `S256` (`dex-playground`), tự giải mã JWT và bấm thử `/userinfo`, `/introspect`, `Refresh`, `/revoke`, `/logout` ngay trên trình duyệt.
- **Remote & Stdio MCP Server cho AI Agents (`/mcp` & `cmd/mcp`)**:
  - Cho phép Cursor, Antigravity, Claude Code tự động đăng ký OAuth2 Client, cấu hình RBAC, bật Google/GitHub/Facebook, đăng ký Webhook, verify token và sinh code tích hợp — xem tài liệu chi tiết tại [MCP_GUIDE.md](MCP_GUIDE.md).
- **Management Admin API (`api/v2`)**:
  - Listener riêng (`admin_listen_addr`, mặc định `127.0.0.1:5557`) bảo vệ bằng Bearer token, hỗ trợ CRUD Clients, Passwords (+ Verify), List/Revoke Refresh Tokens, Version, Discovery.
  - Kèm sẵn hợp đồng gRPC [api/v2/api.proto](api/v2/api.proto) tương thích Dex.
- **Structured Logging, Audit Trail & Telemetry**:
  - Sử dụng `log/slog` chuẩn Go (`format: "json" | "text"`, `level: debug|info|warn|error`), **tự động che mật khẩu/secret (`[REDACTED]`)** cho các field nhạy cảm (`password`, `client_secret`, `token`, `code`, `authorization`...).
  - **Security Audit Log** (`event_type: "audit"`) ghi nhận đầy đủ các sự kiện bảo mật (`auth.login.success/failed`, `token.issued`, `token.refresh.rejected`, `token.revoked`, `session.global_logout`, `keys.rotated`, `admin.*`) kèm `request_id`.
  - **HTTP Middleware**: tự sinh/kế thừa `X-Request-ID`, access log không bao giờ log raw query string (chống lộ OAuth `code`/`token`), và panic recovery trả `500` an toàn.
  - `/healthz`, `/healthz/live`, `/healthz/ready` (ping Redis), và `/metrics` (Prometheus text format).

## Cấu trúc thư mục (Pragmatic Clean Architecture)

```text
.
├── api/v2/api.proto                        # Hợp đồng gRPC Management API chuẩn Dex
├── cmd/server/main.go                      # Composition root (wiring, dual servers, graceful shutdown)
├── internal/
│   ├── config/config.go                    # JSON config loader + ${ENV} expansion + defaults
│   ├── domain/                             # Core entities, OAuth2 errors, Storage & Connector ports
│   │   ├── models.go
│   │   ├── errors.go
│   │   └── ports.go
│   ├── crypto/                             # RS256 JWT, JWKS, PKCE, PBKDF2-SHA256
│   │   ├── jwt.go
│   │   └── password.go
│   ├── service/                            # Use cases (không phụ thuộc HTTP/SQL)
│   │   ├── auth_service.go
│   │   ├── device_flow.go
│   │   ├── admin_service.go
│   │   ├── auth_service_test.go
│   │   └── device_admin_test.go
│   └── adapter/
│       ├── storage/
│       │   ├── memory/store.go             # In-memory Storage
│       │   └── sqlstore/store.go           # database/sql Storage (Postgres / SQLite / MySQL)
│       ├── connector/
│       │   ├── registry.go
│       │   ├── local/local.go              # Local Password DB
│       │   ├── mock/mock.go                # Mock Federated IdP
│       │   └── oidc/
│       │       ├── oidc.go                 # Real OIDC / OAuth2 upstream connector
│       │       └── oidc_test.go
│       ├── http/                           # Public OIDC + Device Flow UI + /metrics
│       │   ├── server.go
│       │   └── templates.go
│       └── admin/                          # Internal Management API v2 (/api/v2/*)
│           └── server.go
├── config.example.json                     # Cấu hình mẫu
└── DEX_CLONE_SPEC.md                       # Đặc tả REA (Reverse Engineer Anything)
```

## Chạy ứng dụng & Test

> Yêu cầu: **Go 1.22+** (`winget install GoLang.Go` trên Windows).

```powershell
# Chạy toàn bộ test (OIDC + PKCE + Refresh Rotation + Key Rotation + Device Flow + Admin API + Upstream OIDC)
go test -v ./...

# Chạy server (Public OIDC :5556 + Admin API :5557)
go run ./cmd/server -config .\config.example.json
```

## Ví dụ sử dụng nhanh

### 1. Device Authorization Flow (CLI)
```powershell
curl -X POST http://127.0.0.1:5556/device/code `
  -d "client_id=example-cli&scope=openid+email+offline_access"
# Mở verification_uri trên trình duyệt -> nhập user_code -> đăng nhập -> poll /token:
curl -X POST http://127.0.0.1:5556/token `
  -d "grant_type=urn:ietf:params:oauth:grant-type:device_code&client_id=example-cli&device_code=<DEVICE_CODE>"
```

### 2. Management Admin API (`:5557/api/v2`)
```powershell
# Tạo OAuth2 Client mới khi server đang chạy
curl -X POST http://127.0.0.1:5557/api/v2/clients `
  -H "Authorization: Bearer dev-admin-token" `
  -H "Content-Type: application/json" `
  -d '{"id":"my-service","name":"My Service","redirect_uris":["http://localhost:3000/callback"]}'

# Liệt kê & thu hồi Refresh Token
curl -H "Authorization: Bearer dev-admin-token" http://127.0.0.1:5557/api/v2/refresh-tokens
```

### 3. Kết nối Upstream IdP thật (Google / GitHub / Facebook / Keycloak)
Thêm vào mảng `connectors` trong `config.example.json`:
```json
"connectors": [
  {
    "type": "google",
    "id": "google",
    "name": "Google",
    "config": {
      "client_id": "${GOOGLE_CLIENT_ID}",
      "client_secret": "${GOOGLE_CLIENT_SECRET}",
      "redirect_uri": "http://127.0.0.1:5556/callback"
    }
  },
  {
    "type": "github",
    "id": "github",
    "name": "GitHub",
    "config": {
      "client_id": "${GITHUB_CLIENT_ID}",
      "client_secret": "${GITHUB_CLIENT_SECRET}",
      "redirect_uri": "http://127.0.0.1:5556/callback",
      "load_orgs": true
    }
  },
  {
    "type": "facebook",
    "id": "facebook",
    "name": "Facebook",
    "config": {
      "client_id": "${FACEBOOK_CLIENT_ID}",
      "client_secret": "${FACEBOOK_CLIENT_SECRET}",
      "redirect_uri": "http://127.0.0.1:5556/callback"
    }
  }
]
```

### 4. Thu hồi Token (RFC 7009), Introspect (RFC 7662) & Redis Global Logout
```powershell
# 1. Thu hồi Access Token (JWT bị blacklist theo jti trong Redis với TTL = exp - now)
curl -X POST http://127.0.0.1:5556/revoke `
  -u example-app:example-app-secret `
  -d "token=<ACCESS_TOKEN>&token_type_hint=access_token"

# 2. Kiểm tra trạng thái token (RFC 7662 -> {"active": false})
curl -X POST http://127.0.0.1:5556/introspect `
  -u example-app:example-app-secret `
  -d "token=<ACCESS_TOKEN>"

# 3. User tự logout khỏi tất cả thiết bị
curl -X POST "http://127.0.0.1:5556/logout?all_devices=true" `
  -H "Authorization: Bearer <ACCESS_TOKEN>"

# 4. Admin ép đăng xuất toàn bộ phiên của 1 user (xóa mọi RefreshToken + chặn mọi JWT cũ)
curl -X POST http://127.0.0.1:5557/api/v2/users/08a8684b-db88-4b73-90a9-3cd1661f5466/revoke-all `
  -H "Authorization: Bearer dev-admin-token"
```

Để bật **Redis** thay cho in-memory blacklist, chỉnh `config.example.json`:
```json
"revocation": {
  "type": "redis",
  "redis": {
    "addr": "127.0.0.1:6379",
    "password": "",
    "db": 0,
    "key_prefix": "dex:"
  }
}
```

### 5. Chuyển sang PostgreSQL / SQLite
Chỉ cần import SQL driver (ví dụ `_ "github.com/jackc/pgx/v5/stdlib"` hoặc `_ "modernc.org/sqlite"`) trong `cmd/server/main.go` và cấu hình trong `config.example.json`:
```json
"storage": {
  "type": "postgres",
  "driver": "pgx",
  "dsn": "postgres://dex:secret@localhost:5432/dex?sslmode=disable"
}
```
