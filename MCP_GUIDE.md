# Hướng dẫn tích hợp MCP Server (`aegis-auth-mcp`)

**Aegis Auth** tích hợp sẵn **Model Context Protocol (MCP) Server** (chuẩn JSON-RPC 2.0, `protocolVersion: 2024-11-05`) để các AI Coding Agent (**Antigravity, Cursor, Claude Code, Windsurf, Claude Desktop**) có thể **tự động kết nối & cấu hình Auth** cho ứng dụng của bạn chỉ bằng lời nhắc (prompt) — không cần thao tác tay.

---

## 1. Hai chế độ kết nối MCP

### Cách 1 (Khuyên dùng): Remote Streamable HTTP (`POST /mcp` trên Render)
Không cần cài Go hay build binary ở máy local — AI Agent kết nối trực tiếp tới server đang chạy trên Render (bảo vệ bằng `Authorization: Bearer <ADMIN_TOKEN>`).

Thêm vào file cấu hình MCP của IDE / AI Client (xem mẫu [mcp.example.json](mcp.example.json)):

```json
{
  "mcpServers": {
    "aegis-auth": {
      "url": "https://<your-app>.onrender.com/mcp",
      "headers": {
        "Authorization": "Bearer <YOUR_ADMIN_TOKEN>"
      }
    }
  }
}
```

#### Kiểm tra nhanh bằng `curl`
```powershell
# 1. Kiểm tra metadata MCP server
curl.exe -H "Authorization: Bearer <YOUR_ADMIN_TOKEN>" https://<your-app>.onrender.com/mcp

# 2. Liệt kê toàn bộ MCP tools (JSON-RPC 2.0)
curl.exe -X POST https://<your-app>.onrender.com/mcp `
  -H "Authorization: Bearer <YOUR_ADMIN_TOKEN>" `
  -H "Content-Type: application/json" `
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
```

---

### Cách 2: Local Stdio Binary (`cmd/mcp`)
Dành cho các MCP client cũ chỉ hỗ trợ transport `stdio` (như Claude Desktop bản cũ):

1. Build binary:
   ```powershell
   go build -o aegis-mcp.exe ./cmd/mcp
   ```
2. Khai báo trong cấu hình MCP client:
   ```json
   {
     "mcpServers": {
       "aegis-auth": {
         "command": "C:\\path\\to\\aegis-mcp.exe",
         "env": {
           "AUTH_BASE_URL": "https://<your-app>.onrender.com",
           "AUTH_ADMIN_TOKEN": "<YOUR_ADMIN_TOKEN>",
           "AUTH_GUIDE_PATH": "C:\\path\\to\\AI_GUIDE.md"
         }
       }
     }
   }
   ```
   *(Lưu ý: `cmd/mcp` ghi toàn bộ log ra `stderr`, dành riêng `stdout` cho JSON-RPC frames theo đúng chuẩn MCP stdio.)*

---

## 2. Danh mục 11 MCP Tools có sẵn

| Tool | Chức năng | Tham số chính |
|---|---|---|
| `get_oidc_discovery` | Lấy OIDC Discovery metadata (`/.well-known/openid-configuration`) | *(không có)* |
| `setup_app_client` | Đăng ký OAuth2 Client mới, trả về ngay `client_id`, `client_secret`, bộ biến `.env` và `sample_authorize_url` | `name`, `redirect_uris[]`, `id`, `public`, `allowed_grant_types[]`, `allowed_scopes[]`, `trusted_peers[]`, `permissions`, `connector_id` |
| `list_clients` | Liệt kê toàn bộ OAuth2 Clients đã đăng ký | *(không có)* |
| `delete_client` | Xóa một OAuth2 Client | `id` |
| `get_service_permissions` | Xem cấu hình RBAC (`permissions`, `allowed_grant_types`, `allowed_scopes`, `trusted_peers`) của một service | `client_id` |
| `configure_service_permissions` | Đồng bộ quyền theo role (`role_permissions`) hoặc subject (`permissions`), giới hạn grant types / scopes cho service | `client_id`, `role_permissions` (map `role -> perms[]`, tự chuẩn hóa thành `group:<role>`), `permissions`, `allowed_grant_types`, `allowed_scopes`, `trusted_peers` |
| `create_local_user` | Tạo tài khoản End-User trong Local Password DB | `email`, `username`, `password`, `user_id` |
| `configure_connector` | Bật & lưu nóng Upstream IdP (**Google, GitHub, Facebook, OIDC**) không cần restart server | `type` (`google`\|`github`\|`facebook`\|`oidc`), `id`, `name`, `client_id`, `client_secret`, `issuer`, `scopes[]`, `load_orgs` |
| `register_webhook` | Đăng ký Outbound Auth Webhook ký HMAC-SHA256 | `id`, `url`, `secret`, `events[]` (mặc định `["*"]`) |
| `verify_token` | Kiểm tra hợp lệ JWT + Redis blacklist + Global Logout + RBAC permission qua `/webhook/verify` | `token`, `required_permission`, `required_scope`, `required_audience` |
| `generate_integration_snippet` | Sinh sẵn code tích hợp OIDC chuẩn cho framework đích | `framework` (`nextjs`\|`express`\|`go`\|`fastapi`\|`nginx`), `client_id`, `redirect_uri`, `connector_id` |

---

## 3. MCP Resources

| Resource URI | MIME Type | Nội dung |
|---|---|---|
| `aegis://ai-guide` | `text/markdown` | Đọc toàn bộ tài liệu [AI_GUIDE.md](AI_GUIDE.md) (OIDC, PKCE, Webhook HMAC, Token Exchange RFC 8693, gRPC mTLS) giúp AI Agent hiểu rõ mọi giao thức của Auth Server. |

---

## 4. Ví dụ Prompt thực tế cho AI Agent

Sau khi gắn MCP `aegis-auth` vào Cursor / Antigravity / Claude Code, bạn chỉ cần gõ:

- **Onboarding app Next.js mới**:
  > *"Dùng MCP `aegis-auth` gọi `setup_app_client` tạo client cho app Next.js với redirect URI `http://localhost:3000/api/auth/callback`, sau đó gọi `generate_integration_snippet` cho `nextjs` và ghi biến môi trường vào `.env.local`."*
- **Cấu hình RBAC cho microservice**:
  > *"Dùng `configure_service_permissions` trên client `orders-api`: gán role `admin` có quyền `orders:*`, role `viewer` có quyền `orders:read`."*
- **Bật đăng nhập GitHub**:
  > *"Dùng `configure_connector` bật provider `github` với `load_orgs: true`."*
- **Kiểm tra token khi debug**:
  > *"Dùng `verify_token` kiểm tra token `<JWT>` xem có quyền `orders:write` và đã bị blacklist trên Upstash Redis chưa."*

---

## 5. Lưu ý bảo mật

1. **Bảo vệ `ADMIN_TOKEN`**: Endpoint `/mcp` có quyền quản trị toàn bộ Auth Server; luôn đặt `ADMIN_TOKEN` ngẫu nhiên dài (trên Render đã bật `generateValue: true` trong [render.yaml](render.yaml)) và kiểm tra bằng `subtle.ConstantTimeCompare`.
2. **Không commit token thật**: File [mcp.example.json](mcp.example.json) chỉ chứa giá trị mẫu; khi cấu hình thật hãy đặt ở file config local của IDE (ngoài Git).
3. **Luôn dùng HTTPS** khi gọi `/mcp` trên production để tránh lộ Bearer token trên đường truyền.
