# Clean-Room Specification (REA): Dex Authentication App (`dexidp/dex`)

Tài liệu này phân tích ngược (Reverse Engineer Anything — theo phương pháp clean-room) toàn bộ hành vi, kiến trúc, giao diện, máy trạng thái, giao thức mạng, cấu trúc lưu trữ, cấu hình và các trường hợp biên (edge cases) của **Dex (`dexidp/dex`)** — một dịch vụ xác thực OpenID Connect (OIDC) & OAuth 2.0 Identity Provider (IdP) mã nguồn mở thuộc CNCF.

Mục tiêu: cung cấp một bản đặc tả hoàn chỉnh (`CLONE_SPEC`) để hiểu sâu cơ chế vận hành hoặc xây dựng lại một Auth App tương đương từ đầu.

---

## 1. Tổng quan hệ thống (System Overview)

- **Vai trò cốt lõi**: Hoạt động như một **Identity Broker / Federated OIDC Provider**. Thay vì mỗi ứng dụng phải tự tích hợp từng nhà cung cấp định danh (Google, GitHub, LDAP, SAML, Azure AD...), các ứng dụng chỉ cần giao tiếp chuẩn **OpenID Connect (OIDC)** với Dex; Dex sẽ ủy quyền xác thực lên các nguồn định danh phía sau (Upstream IdPs) thông qua **Connectors**.
- **Nguyên tắc thiết kế**:
  - **Application layer stateless**: Mọi trạng thái runtime (phiên đăng nhập đang chờ, mã xác thực, refresh token, khóa ký JWT, danh sách client) đều được đẩy xuống tầng **Storage** trừu tượng → chạy được nhiều replica phía sau Load Balancer mà không cần sticky session.
  - **Không bắt buộc quản lý user database riêng**: Chỉ lưu trữ thông tin phiên và metadata tối thiểu (tùy chọn bật `enablePasswordDB` cho tài khoản nội bộ).
  - **Pluggable toàn diện**: Cả tầng **Storage** và tầng **Connector** đều được tách qua interface rõ ràng.

---

## 2. Kiến trúc tổng thể (Architecture)

```mermaid
flowchart LR
    Client["Client App\n(Web / CLI / K8s / Mobile)"]
    Admin["Admin / Operator\n(gRPC Client)"]

    subgraph Dex["Dex Auth Server"]
        HTTP["Public HTTP Server\n(OIDC / OAuth2 / UI)"]
        GRPC["Management gRPC API\n(api/v2, mTLS)"]
        Core["Auth Engine & Token Signer\n(JWT RS256 / PKCE)"]
        Rotator["Background Loops\n(Key Rotation & GC)"]
        ConnMgr["Connector Registry\n(OIDC / LDAP / SAML / OAuth2 / Local)"]
        StoreIface["Storage Interface"]
    end

    Upstream["Upstream IdPs\n(Google, GitHub, LDAP, SAML...)"]
    DB["Storage Backend\n(Postgres / MySQL / SQLite / K8s CRD / etcd / Memory)"]

    Client -->|"OIDC / OAuth2 HTTPS"| HTTP
    Admin -->|"gRPC + TLS/mTLS"| GRPC
    HTTP --> Core
    GRPC --> StoreIface
    Core --> ConnMgr
    Core --> StoreIface
    Rotator --> StoreIface
    ConnMgr -->|"Auth / Refresh"| Upstream
    StoreIface --> DB
```

---

## 3. Tính năng & Màn hình người dùng (User-Visible Features & UI Screens)

Dex render UI server-side bằng HTML templates (hỗ trợ tùy biến theme: `logoURL`, `issuer`, CSS).

| Màn hình / Route | Mục đích | Hành vi & Logic hiển thị |
|---|---|---|
| **Chọn Connector** (`GET /auth`) | Cho người dùng chọn phương thức đăng nhập (VD: GitHub, LDAP, Google) | Tự động **bỏ qua** nếu chỉ có đúng 1 connector, hoặc request truyền sẵn tham số `connector_id`. |
| **Đăng nhập Password / LDAP** (`GET/POST /auth/{connector_id}`) | Form nhập `login` (email/username) và `password` | Hiện lỗi `Invalid Email Address and password` khi sai thông tin, giữ nguyên state của `AuthRequest`. |
| **Màn hình Consent / Approval** (`GET/POST /approval`) | Hiển thị tên Client, danh sách quyền (`scopes`) và nút **Grant Access / Cancel** | Có thể bỏ qua tự động nếu cấu hình `oauth2.skipApprovalScreen: true`. |
| **Out-of-Band (OOB) Copy Code** | Hiển thị `AuthCode` trên trình duyệt cho CLI copy thủ công | Kích hoạt khi `redirect_uri` là `urn:ietf:params:oauth:2.0:oob` (nếu Client được phép). |
| **Device Flow Verification** (`GET/POST /device`) | Form nhập `user_code` để xác thực thiết bị không có trình duyệt (CLI, TV, IoT) | Xác thực `user_code` hợp lệ → chuyển qua luồng chọn Connector & đăng nhập bình thường → hiện trang thành công. |
| **Trang Lỗi** (`error.html`) | Hiển thị mã lỗi & mô tả thân thiện | Dùng khi `client_id` hoặc `redirect_uri` không hợp lệ (không được redirect về URI chưa xác minh để tránh Open Redirect). |

---

## 4. Máy trạng thái & Luồng nghiệp vụ (State Machines & Flows)

### 4.1. Authorization Code Flow (có hỗ trợ PKCE)

```mermaid
sequenceDiagram
    participant U as User / Browser
    participant C as Client App
    participant D as Dex Server
    participant S as Storage
    participant I as Upstream IdP

    C->>U: Redirect GET /auth?client_id&redirect_uri&response_type=code&scope&state&nonce&code_challenge
    U->>D: GET /auth
    D->>S: Validate Client & RedirectURI; Create AuthRequest (TTL)
    alt Nhiều connector & không có connector_id
        D->>U: Render màn hình chọn Connector
        U->>D: Chọn Connector
    end
    D->>I: Redirect sang Upstream IdP (hoặc render form LDAP/Local)
    U->>I: Xác thực danh tính
    I->>D: Callback GET /callback?code=...&state=<AuthRequest.ID>
    D->>I: Exchange code & lấy Claims (UserID, Email, Groups)
    D->>S: Update AuthRequest (LoggedIn=true, Claims, ConnectorData)
    alt skipApprovalScreen = false
        D->>U: Render /approval
        U->>D: POST /approval (approval=approve)
    end
    D->>S: Delete AuthRequest; Create AuthCode (ngắn hạn)
    D->>U: Redirect về redirect_uri?code=<AuthCode>&state=<State>
    U->>C: Gửi AuthCode
    C->>D: POST /token (grant_type=authorization_code, code, client_id, client_secret/code_verifier)
    D->>S: Verify & Delete AuthCode (dùng 1 lần); nếu có offline_access → tạo RefreshToken & OfflineSessions
    D->>C: Trả về {access_token, token_type, expires_in, id_token (JWT), refresh_token}
```

### 4.2. Refresh Token Flow & Rotation
1. Client gửi `POST /token` với `grant_type=refresh_token` và `refresh_token`.
2. Dex giải mã/tra cứu bản ghi `RefreshToken` trong Storage.
3. **Kiểm tra Rotation & Reuse Grace Period**:
   - Nếu token khớp `Token` hiện tại → hợp lệ.
   - Nếu token khớp `ObsoleteToken` và còn nằm trong khoảng `reuseInterval` (chống race condition khi nhiều request cùng refresh song song) → hợp lệ.
   - Nếu khớp `ObsoleteToken` nhưng đã quá `reuseInterval` → nghi ngờ bị đánh cắp → từ chối (`invalid_grant`).
4. Nếu Connector hỗ trợ `RefreshConnector`: gọi upstream để làm mới `Claims` (ví dụ cập nhật `Groups` mới nhất từ LDAP/OIDC).
5. Sinh token mới, cập nhật `ObsoleteToken = oldToken`, `Token = newToken`, `LastUsed = now`, và phát hành ID Token mới.

### 4.3. Device Authorization Grant Flow (RFC 8628)
1. Thiết bị/CLI gọi `POST /device/code` → Dex tạo `DeviceRequest` & `DeviceToken` (trạng thái `pending`), trả về `device_code`, `user_code`, `verification_uri`, `interval`, `expires_in`.
2. Người dùng mở `verification_uri` (`/device`), nhập `user_code` và đăng nhập qua Connector.
3. Thiết bị poll `POST /token` (`grant_type=urn:ietf:params:oauth:grant-type:device_code`):
   - Chưa xong → trả `authorization_pending` (hoặc `slow_down` nếu poll nhanh hơn `interval`).
   - Đã duyệt → trả `id_token`, `access_token`, `refresh_token` và xóa `DeviceToken`.

### 4.4. Cross-Client Trust (Audience Exchange)
- Client A có thể yêu cầu scope đặc biệt `audience:server:client_id:<ClientB_ID>`.
- Nếu Client B liệt kê Client A trong danh sách `TrustedPeers`, Dex sẽ phát hành ID Token có `aud` chứa cả Client B (dùng phổ biến khi CLI đăng nhập để gọi Backend API / Kubernetes API Server).

### 4.5. Background Loops
- **Key Rotation Loop**: Kiểm tra `Keys.NextRotation`. Khi đến hạn, sinh cặp khóa RSA 2048-bit mới, đẩy khóa cũ sang `VerificationKeys` (với `Expiry = now + idTokensValidFor`), đặt khóa mới làm `SigningKey`, cập nhật `NextRotation = now + signingKeysExpiry`.
- **Garbage Collection (GC) Loop**: Định kỳ dọn dẹp các bản ghi hết hạn (`AuthRequest`, `AuthCode`, `DeviceRequest`, `DeviceToken`, và `VerificationKeys` đã quá hạn).

---

## 5. Giao thức mạng & API Endpoints

### 5.1. Public HTTP / OIDC / OAuth2 Endpoints

| Method & Path | Mô tả | Input chính | Output chính |
|---|---|---|---|
| `GET /.well-known/openid-configuration` | OIDC Discovery | — | JSON metadata (`issuer`, `authorization_endpoint`, `token_endpoint`, `jwks_uri`, `userinfo_endpoint`, `device_authorization_endpoint`, `scopes_supported`, `response_types_supported`, `code_challenge_methods_supported`) |
| `GET /keys` | JWKS public keys để verify JWT | — | `{ "keys": [ { "kty": "RSA", "kid": "...", "alg": "RS256", "use": "sig", "n": "...", "e": "..." } ] }` |
| `GET /auth` | Khởi tạo luồng OIDC/OAuth2 | `client_id`, `redirect_uri`, `response_type`, `scope`, `state`, `nonce`, `connector_id`, `code_challenge`, `code_challenge_method` | Redirect hoặc HTML chọn connector |
| `GET/POST /auth/{connector_id}` | Đăng nhập qua connector cụ thể | Credentials (LDAP/Local) hoặc redirect | Redirect sang Upstream IdP hoặc `/approval` |
| `GET/POST /callback` | Callback từ Upstream IdP (OAuth2/OIDC/SAML) | `code`, `state` (hoặc `SAMLResponse`) | Redirect `/approval` hoặc `redirect_uri` |
| `GET/POST /approval` | Xác nhận consent | `req` (`AuthRequest.ID`), `approval` | Redirect về Client `redirect_uri` |
| `POST /token` | Đổi code / refresh token / device code / password grant | `grant_type`, `code`, `redirect_uri`, `refresh_token`, `code_verifier`, Basic Auth hoặc `client_id` + `client_secret` | JSON `{ access_token, token_type, expires_in, refresh_token, id_token }` |
| `GET /userinfo` | Trả về thông tin user theo Bearer Access Token | Header `Authorization: Bearer <token>` | JSON claims (`sub`, `name`, `email`, `email_verified`, `groups`) |
| `POST /device/code` | Bắt đầu Device Flow | `client_id`, `scope` | `{ device_code, user_code, verification_uri, verification_uri_complete, expires_in, interval }` |
| `GET/POST /device` | UI nhập `user_code` | `user_code` | HTML form / redirect auth |
| `GET /healthz`, `/healthz/live`, `/healthz/ready` | Health checks | — | `200 OK` |
| `GET /metrics` | Prometheus metrics (tùy chọn telemetry server) | — | Prometheus text format |

### 5.2. Management gRPC API (`api/v2/api.proto`)
Mặc định **tắt**; khi bật yêu cầu cấu hình địa chỉ lắng nghe + TLS (khuyến nghị mTLS với `tlsClientCA`).

- **Clients**: `CreateClient`, `UpdateClient`, `DeleteClient`, `GetClient`, `ListClients`
- **Passwords (Local DB)**: `CreatePassword`, `UpdatePassword`, `DeletePassword`, `ListPasswords`, `VerifyPassword`
- **Connectors**: `CreateConnector`, `UpdateConnector`, `DeleteConnector`, `ListConnectors`
- **Refresh Tokens**: `ListRefresh`, `RevokeRefresh`
- **System**: `GetVersion`, `GetDiscovery`

---

## 6. Cấu trúc dữ liệu & Lưu trữ (Persistence Layout)

Tầng `Storage` quản lý 10 thực thể dữ liệu cốt lõi (hỗ trợ backend: **PostgreSQL, MySQL, SQLite3, Kubernetes CRDs, etcd v3, In-Memory**):

| Entity | Vai trò | Trường dữ liệu chính |
|---|---|---|
| `AuthRequest` | Trạng thái 1 lần đăng nhập đang diễn ra | `ID`, `ClientID`, `ResponseTypes[]`, `Scopes[]`, `RedirectURI`, `Nonce`, `State`, `ForceApprovalPrompt`, `LoggedIn`, `Claims`, `Expiry`, `ConnectorID`, `ConnectorData[]`, `PKCE {CodeChallenge, CodeChallengeMethod}` |
| `AuthCode` | Mã xác thực dùng 1 lần sau khi login thành công | `ID`, `ClientID`, `RedirectURI`, `Nonce`, `Scopes[]`, `ConnectorID`, `ConnectorData[]`, `Claims`, `Expiry`, `PKCE` |
| `RefreshToken` | Token làm mới phiên dài hạn | `ID`, `Token`, `ObsoleteToken`, `CreatedAt`, `LastUsed`, `ClientID`, `ConnectorID`, `ConnectorData[]`, `Claims`, `Nonce`, `Scopes[]` |
| `OfflineSessions` | Ánh xạ User ↔ các RefreshToken đang hoạt động theo Client | `UserID`, `ConnID`, `Refresh` (map `ClientID -> RefreshTokenRef`), `ConnectorData[]` |
| `DeviceRequest` | Yêu cầu đang chờ nhập `user_code` | `UserCode`, `DeviceCode`, `ClientID`, `ClientSecret`, `Scopes[]`, `Expiry` |
| `DeviceToken` | Kết quả polling cho Device Flow | `DeviceCode`, `Status` (`pending`/`approved`), `Token`, `Expiry`, `LastRequestTime`, `PollIntervalSeconds` |
| `Keys` | Cặp khóa ký JWT và lịch xoay khóa | `SigningKey` (JWK private), `SigningKeyPub` (JWK public), `VerificationKeys[]` (khóa cũ + `Expiry`), `NextRotation` |
| `Client` | Ứng dụng OAuth2/OIDC đã đăng ký | `ID`, `Secret`, `RedirectURIs[]`, `TrustedPeers[]`, `Public` (bool), `Name`, `LogoURL` |
| `Connector` | Cấu hình nguồn định danh upstream | `ID`, `Type`, `Name`, `Config` (JSON bytes) |
| `Password` | Tài khoản nội bộ (khi bật `enablePasswordDB`) | `Email` (key), `Hash` (bcrypt), `Username`, `UserID` |

---

## 7. Hệ thống Connector (Pluggable Interfaces)

Mọi Connector đều ánh xạ kết quả xác thực về một struct chuẩn `Identity`:
`{ UserID, Username, PreferredUsername, Email, EmailVerified, Groups[], ConnectorData[] }`.

Dex phân loại Connector theo 4 hành vi (interfaces):
1. **`CallbackConnector`**: Dành cho OAuth2 / OIDC (Google, GitHub, GitLab, Microsoft, LinkedIn, Bitbucket, Generic OIDC). Cung cấp `LoginURL(scopes, callbackURL, state)` và `HandleCallback(scopes, request)`.
2. **`PasswordConnector`**: Dành cho xác thực trực tiếp bằng username/password (LDAP/AD, Local Password DB). Cung cấp `Login(ctx, scopes, username, password)`.
3. **`SAMLConnector`**: Dành cho SAML 2.0 (POST binding). Cung cấp `POSTData(scopes, id)` và `HandlePOST(scopes, samlResponse, inResponseTo)`.
4. **`RefreshConnector`** *(tùy chọn bổ sung)*: Cho phép làm mới claims/groups từ upstream khi client dùng `refresh_token`.

---

## 8. Định dạng cấu hình (Configuration Format — `config.yaml`)

```yaml
issuer: https://dex.example.com/dex

storage:
  type: postgres # sqlite3 | postgres | mysql | kubernetes | etcd | memory
  config:
    host: localhost
    port: 5432
    database: dex
    user: dex
    password: secret

web:
  http: 0.0.0.0:5556
  # hoặc https: 0.0.0.0:5554 + tlsCert + tlsKey
  allowedOrigins: ["*"]

grpc:
  addr: 127.0.0.1:5557
  tlsCert: /path/to/server.crt
  tlsKey: /path/to/server.key
  tlsClientCA: /path/to/ca.crt

expiry:
  signingKeys: "6h"
  idTokens: "24h"
  authRequests: "24h"
  deviceRequests: "5m"
  refreshTokens:
    reuseInterval: "3s"
    validIfNotUsedFor: "2160h"
    absoluteLifetime: "3960h"

oauth2:
  responseTypes: ["code"]
  skipApprovalScreen: false
  alwaysShowLoginScreen: false
  passwordConnector: local # cho phép Resource Owner Password Credentials grant

enablePasswordDB: true
staticPasswords:
  - email: "admin@example.com"
    hash: "$2a$10$..." # bcrypt hash
    username: "admin"
    userID: "08a8684b-db88-4b73-90a9-3cd1661f5466"

staticClients:
  - id: example-app
    redirectURIs:
      - 'http://127.0.0.1:5555/callback'
    name: 'Example App'
    secret: ZXhhbXBsZS1hcHAtc2VjcmV0

connectors:
  - type: github
    id: github
    name: GitHub
    config:
      clientID: $GITHUB_CLIENT_ID
      clientSecret: $GITHUB_CLIENT_SECRET
      redirectURI: https://dex.example.com/dex/callback

frontend:
  issuer: "My Auth App"
  theme: "light"
  logoURL: "https://example.com/logo.png"
```

---

## 9. Định dạng Token & Mật mã (Cryptography & Token Format)

- **Thuật toán ký ID Token**: Mặc định **RSA 2048-bit (`RS256`)**, header JWT có `kid` tương ứng với khóa công khai tại `/keys`.
- **Cấu trúc Payload của ID Token (JWT)**:
  - `iss`: URL của Dex issuer.
  - `sub`: Chuỗi **base64 (URL-safe) của protobuf `{ user_id, conn_id }`** — đảm bảo duy nhất toàn cục kể cả khi 2 connector khác nhau có trùng `user_id`.
  - `aud`: `client_id` (hoặc mảng client IDs khi dùng `TrustedPeers`).
  - `exp`, `iat`: Thời điểm hết hạn và phát hành (Unix timestamp).
  - `at_hash`: Hash nửa đầu của `access_token` (theo chuẩn OIDC).
  - `nonce`: Giá trị chống replay từ request ban đầu (nếu có).
  - `email`, `email_verified`, `name`, `preferred_username`: Trả về khi scope có `email` / `profile`.
  - `groups`: Mảng tên nhóm (trả về khi scope có `groups`).
  - `federated_claims`: `{ connector_id, user_id }` (khi scope có `federated:id`).
- **Mật khẩu Local**: Hash bằng **bcrypt** (so sánh constant-time).
- **Secrets & Tokens**: Sinh bằng `crypto/rand` (cryptographically secure PRNG).

---

## 10. Hành vi lỗi & Các trường hợp biên (Error Behaviors & Edge Cases)

### 10.1. Mã lỗi chuẩn OAuth2 / OIDC
- `invalid_request`: Thiếu tham số bắt buộc, `code_challenge` sai định dạng, `redirect_uri` không hợp lệ.
- `unauthorized_client`: Client không tồn tại, sai `client_secret`, hoặc không được dùng `grant_type` tương ứng.
- `invalid_grant`: `AuthCode` hết hạn / đã dùng rồi / sai `redirect_uri` / sai `code_verifier` (PKCE); hoặc `RefreshToken` đã bị thu hồi / hết hạn / bị tái sử dụng quá `reuseInterval`.
- `invalid_scope`: Yêu cầu scope không hỗ trợ hoặc cross-client audience không nằm trong `TrustedPeers`.
- `access_denied`: Người dùng bấm Cancel ở màn hình `/approval` hoặc từ chối ở Upstream IdP.
- `authorization_pending` / `slow_down` / `expired_token`: Các mã lỗi polling đặc thù của Device Flow.

### 10.2. Edge Cases bắt buộc phải xử lý khi xây dựng lại
1. **Chống Open Redirect**: Tuyệt đối **không** redirect lỗi về `redirect_uri` nếu `client_id` không tồn tại hoặc `redirect_uri` chưa đăng ký; phải hiển thị trang lỗi trực tiếp tại Dex.
2. **Public Client (CLI / SPA / Mobile)**:
   - Không có `client_secret` cố định → cho phép `redirect_uri` dạng `http://localhost:<random_port>/...` hoặc `http://127.0.0.1:<random_port>/...` hoặc OOB.
   - Bắt buộc kiểm tra **PKCE (`S256`)** để chống đánh cắp `AuthCode`.
3. **AuthCode dùng đúng 1 lần (Single-Use)**: Ngay khi đổi `AuthCode` thành công ở `/token`, phải xóa nguyên tử (atomic delete) khỏi Storage để chặn replay attack.
4. **Refresh Token Race Condition**: Khi frontend/microservice gọi 2 request refresh gần như đồng thời, `reuseInterval` (mặc định vài giây) cho phép token cũ vừa bị xoay vòng (`ObsoleteToken`) vẫn thành công thay vì làm văng phiên người dùng.
5. **Xác thực Token khi đang Rotation**: Endpoint `/keys` phải trả về **cả `SigningKeyPub` hiện tại lẫn các `VerificationKeys` cũ chưa hết hạn** để các app đang giữ JWT cũ không bị lỗi verify chữ ký đột ngột.
6. **Xung đột `UserID` giữa các Connector**: Vì `sub` mã hóa cặp `(user_id, conn_id)`, user có ID `123` ở GitHub và `123` ở LDAP sẽ không bao giờ bị trùng danh tính.
7. **Concurrent Storage Updates**: Tầng Storage phải dùng Optimistic Locking / Transaction (VD: `UpdateRefreshToken` nhận callback `updater func(old) (new, error)`) để tránh mất dữ liệu khi nhiều replica cùng cập nhật `OfflineSessions` hoặc `Keys`.
