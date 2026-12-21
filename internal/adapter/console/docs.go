package console

import "html/template"

var docsTmpl = template.Must(template.New("docs").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{{.IssuerName}} — Documentation &amp; Implementation Guide</title>
  <style>
    /* Classic Dex clean light documentation theme */
    :root {
      --bg: #efefef;
      --surface: #ffffff;
      --border: #dcdcdc;
      --text: #222222;
      --muted: #555555;
      --accent: #3399ff;
      --accent-hover: #2186eb;
    }
    * { box-sizing: border-box; }
    html { scroll-behavior: smooth; }
    body {
      margin: 0;
      min-height: 100vh;
      font-family: "Source Sans Pro", "Segoe UI", -apple-system, BlinkMacSystemFont, Roboto, Helvetica, Arial, sans-serif;
      background-color: var(--bg);
      color: var(--text);
      line-height: 1.6;
      -webkit-font-smoothing: antialiased;
    }
    header {
      position: sticky;
      top: 0;
      z-index: 20;
      height: 56px;
      padding: 0 24px;
      background-color: #ffffff;
      border-bottom: 1px solid #e0e0e0;
      box-shadow: 0 2px 4px rgba(0, 0, 0, 0.04);
      display: flex;
      align-items: center;
      justify-content: space-between;
    }
    .brand {
      display: flex;
      align-items: center;
      gap: 10px;
      text-decoration: none;
      color: #222222;
      font-size: 17px;
      font-weight: 600;
    }
    .nav-links {
      display: flex;
      align-items: center;
      gap: 14px;
      flex-wrap: wrap;
    }
    .nav-links a {
      text-decoration: none;
      font-size: 13.5px;
      font-weight: 600;
      color: #444444;
      padding: 6px 10px;
      border-radius: 4px;
    }
    .nav-links a:hover { background-color: #f3f4f6; color: #111111; }
    .nav-links a.active { color: var(--accent); background-color: #eef6ff; }
    .nav-links a.cta {
      background-color: var(--accent);
      color: #ffffff;
      border: 1px solid #2684e5;
    }
    .nav-links a.cta:hover { background-color: var(--accent-hover); }

    .layout {
      max-width: 1140px;
      margin: 28px auto;
      padding: 0 20px 64px;
      display: grid;
      grid-template-columns: 240px minmax(0, 1fr);
      gap: 24px;
      align-items: start;
    }
    @media (max-width: 820px) {
      .layout { grid-template-columns: 1fr; }
      aside { position: static !important; }
    }
    aside {
      position: sticky;
      top: 76px;
      background-color: #ffffff;
      border: 1px solid var(--border);
      border-radius: 4px;
      padding: 16px;
      box-shadow: 0 2px 6px rgba(0, 0, 0, 0.04);
    }
    aside h4 {
      margin: 0 0 10px;
      font-size: 12px;
      text-transform: uppercase;
      letter-spacing: 0.05em;
      color: #777777;
    }
    aside a {
      display: block;
      padding: 6px 8px;
      margin-bottom: 2px;
      border-radius: 4px;
      text-decoration: none;
      font-size: 13.5px;
      color: #333333;
      font-weight: 500;
    }
    aside a:hover { background-color: #f3f4f6; color: var(--accent); }

    .doc-card {
      background-color: #ffffff;
      border: 1px solid var(--border);
      border-radius: 4px;
      padding: 28px 32px;
      margin-bottom: 20px;
      box-shadow: 0 2px 6px rgba(0, 0, 0, 0.05);
    }
    .doc-card h1 {
      margin: 0 0 8px;
      font-size: 24px;
      font-weight: 600;
      color: #111111;
    }
    .doc-card h2 {
      margin: 0 0 10px;
      padding-bottom: 8px;
      border-bottom: 1px solid #eaeaea;
      font-size: 18px;
      font-weight: 600;
      color: #111111;
    }
    .doc-card h3 {
      margin: 18px 0 6px;
      font-size: 14.5px;
      font-weight: 600;
      color: #222222;
    }
    .doc-card p, .doc-card li {
      font-size: 14px;
      color: #444444;
    }
    .doc-card ul, .doc-card ol { padding-left: 20px; margin: 8px 0 14px; }
    .doc-card li { margin-bottom: 5px; }

    table { width: 100%; border-collapse: collapse; font-size: 13.5px; margin: 12px 0; }
    th, td { text-align: left; padding: 9px 10px; border-bottom: 1px solid #e6e6e6; vertical-align: top; }
    th { background-color: #fafafa; color: #555555; font-size: 12px; text-transform: uppercase; letter-spacing: 0.04em; }

    code {
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: 12.5px;
      background-color: #f3f4f6;
      padding: 1px 5px;
      border-radius: 3px;
      color: #1f2328;
    }
    .code-wrap {
      position: relative;
      margin: 10px 0 14px;
    }
    pre {
      margin: 0;
      background-color: #f6f8fa;
      border: 1px solid #d8dee4;
      border-radius: 4px;
      padding: 14px 16px;
      overflow-x: auto;
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: 12.5px;
      line-height: 1.5;
      color: #1f2328;
    }
    .copy-btn {
      position: absolute;
      top: 8px;
      right: 8px;
      padding: 4px 9px;
      font-size: 11.5px;
      font-weight: 600;
      border-radius: 3px;
      border: 1px solid #cccccc;
      background-color: #ffffff;
      color: #333333;
      cursor: pointer;
    }
    .copy-btn:hover { background-color: #f0f0f0; }

    .note {
      background-color: #eef6ff;
      border-left: 3px solid var(--accent);
      padding: 10px 14px;
      border-radius: 0 4px 4px 0;
      font-size: 13.5px;
      color: #1e3a5f;
      margin: 12px 0;
    }
    .badge {
      display: inline-block;
      font-size: 11px;
      font-weight: 700;
      padding: 2px 6px;
      border-radius: 3px;
      background-color: #eef6ff;
      color: #0969da;
      border: 1px solid #b6d8ff;
      font-family: ui-monospace, monospace;
    }
  </style>
</head>
<body>
<header>
  <a class="brand" href="/docs">
    <svg width="26" height="26" viewBox="0 0 32 32" fill="none" xmlns="http://www.w3.org/2000/svg">
      <polygon points="16,2 29,9.5 29,22.5 16,30 3,22.5 3,9.5" fill="#3399ff"/>
      <polygon points="16,7 24,11.6 24,20.4 16,25 8,20.4 8,11.6" fill="#ffffff" fill-opacity="0.22"/>
      <path d="M12 16.5L15 19.5L21 13" stroke="#ffffff" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round"/>
    </svg>
    <span>{{.IssuerName}} Docs</span>
  </a>
  <nav class="nav-links">
    <a href="/docs" class="active">Documentation</a>
    <a href="/.well-known/openid-configuration" target="_blank">OIDC Discovery</a>
    <a href="/keys" target="_blank">JWKS</a>
    <a href="/console" class="cta">Open Console &rarr;</a>
  </nav>
</header>

<div class="layout">
  <aside>
    <h4>Implementation Guide</h4>
    <a href="#quickstart">1. Quickstart &amp; Endpoints</a>
    <a href="#oidc-flow">2. Web / Mobile OIDC + PKCE</a>
    <a href="#social-login">3. Google / GitHub / Facebook</a>
    <a href="#webhook-verify">4. Backend Auth (/webhook/verify)</a>
    <a href="#rbac-exchange">5. Service RBAC &amp; Token Exchange</a>
    <a href="#revocation">6. Revoke, Introspect &amp; Logout</a>
    <a href="#outbound-webhooks">7. Outbound Event Webhooks</a>
    <a href="#device-flow">8. Device Flow (CLI / IoT)</a>
    <a href="#mcp-ai">9. Remote MCP for AI Agents</a>
  </aside>

  <main>
    <section id="quickstart" class="doc-card">
      <h1>{{.IssuerName}} &mdash; Developer Documentation</h1>
      <p>Federated OpenID Connect (OIDC) &amp; OAuth 2.0 Identity Broker with RS256 Key Rotation, PKCE, Per-Service RBAC Permissions, Redis JWT Blacklist, Inbound/Outbound Webhooks, mTLS gRPC, and Remote MCP.</p>
      <div class="note">
        <strong>Live Issuer URL:</strong> <code>{{.IssuerURL}}</code> &mdash; All code snippets below are pre-filled with this server URL.
      </div>
      <table>
        <thead><tr><th>Endpoint</th><th>Method</th><th>Purpose</th></tr></thead>
        <tbody>
          <tr><td><code>{{.IssuerURL}}/.well-known/openid-configuration</code></td><td><span class="badge">GET</span></td><td>OIDC Discovery metadata</td></tr>
          <tr><td><code>{{.IssuerURL}}/keys</code></td><td><span class="badge">GET</span></td><td>Public RSA JWKS for JWT signature verification</td></tr>
          <tr><td><code>{{.IssuerURL}}/auth</code></td><td><span class="badge">GET</span></td><td>Interactive OIDC Authorization Code (+ PKCE S256)</td></tr>
          <tr><td><code>{{.IssuerURL}}/token</code></td><td><span class="badge">POST</span></td><td>Token exchange (<code>authorization_code</code>, <code>refresh_token</code>, <code>device_code</code>, <code>password</code>, RFC 8693 <code>token-exchange</code>)</td></tr>
          <tr><td><code>{{.IssuerURL}}/userinfo</code></td><td><span class="badge">GET</span></td><td>User profile claims via <code>Authorization: Bearer</code></td></tr>
          <tr><td><code>{{.IssuerURL}}/webhook/verify</code></td><td><span class="badge">GET/POST</span></td><td>Inbound Auth &amp; RBAC verification (ForwardAuth / API Gateway / Backend)</td></tr>
          <tr><td><code>{{.IssuerURL}}/revoke</code></td><td><span class="badge">POST</span></td><td>RFC 7009 token revocation (Redis JWT <code>jti</code> blacklist + Refresh deletion)</td></tr>
          <tr><td><code>{{.IssuerURL}}/introspect</code></td><td><span class="badge">POST</span></td><td>RFC 7662 active status &amp; permissions check</td></tr>
          <tr><td><code>{{.IssuerURL}}/logout</code></td><td><span class="badge">POST</span></td><td>Self-service logout (<code>?all_devices=true</code> for Global Logout)</td></tr>
          <tr><td><code>{{.IssuerURL}}/mcp</code></td><td><span class="badge">POST</span></td><td>Remote Streamable HTTP MCP Server for AI Agents</td></tr>
        </tbody>
      </table>
    </section>

    <section id="oidc-flow" class="doc-card">
      <h2>2. Web / SPA / Mobile Login (OIDC + PKCE S256)</h2>
      <ol>
        <li>Open <a href="/console">Developer Console</a> &rarr; <strong>OAuth2 Clients</strong> &rarr; register your app with its <code>redirect_uri</code> (e.g. <code>http://localhost:3000/api/auth/callback</code>).</li>
        <li>Copy the generated <code>client_id</code> and <code>client_secret</code> (or check <em>Public Client</em> for SPA/Mobile using PKCE without secret).</li>
        <li>Plug into any OIDC library &mdash; example for <strong>Next.js (Auth.js / NextAuth)</strong>:</li>
      </ol>
      <div class="code-wrap">
        <button class="copy-btn" onclick="copyCode(this)">Copy</button>
        <pre>// auth.ts (NextAuth / Auth.js)
{
  id: "dex-auth",
  name: "{{.IssuerName}}",
  type: "oidc",
  issuer: "{{.IssuerURL}}",
  clientId: process.env.AUTH_CLIENT_ID,
  clientSecret: process.env.AUTH_CLIENT_SECRET,
  authorization: {
    params: {
      scope: "openid email profile groups offline_access",
      // Optional: skip chooser screen and jump straight to Google
      // connector_id: "google",
    },
  },
}</pre>
      </div>
      <h3>Direct Authorize URL &amp; Token Exchange</h3>
      <div class="code-wrap">
        <button class="copy-btn" onclick="copyCode(this)">Copy</button>
        <pre># 1. Redirect user browser to:
{{.IssuerURL}}/auth?client_id=YOUR_CLIENT_ID&amp;redirect_uri=http://localhost:3000/callback&amp;response_type=code&amp;scope=openid+email+profile+offline_access&amp;state=RANDOM&amp;code_challenge=S256_HASH&amp;code_challenge_method=S256

# 2. Exchange authorization code on your backend:
curl -X POST "{{.IssuerURL}}/token" \
  -u "YOUR_CLIENT_ID:YOUR_CLIENT_SECRET" \
  -d "grant_type=authorization_code&amp;code=AUTH_CODE&amp;redirect_uri=http://localhost:3000/callback&amp;code_verifier=VERIFIER"</pre>
      </div>
    </section>

    <section id="social-login" class="doc-card">
      <h2>3. Connecting Google, GitHub &amp; Facebook (Identity Broker)</h2>
      <p>Configure each upstream social provider <strong>once</strong> on this Auth Server. All downstream apps automatically inherit social login without needing Google/GitHub secrets.</p>
      <ol>
        <li>In Google Cloud Console / GitHub OAuth Apps / Facebook Developers, set <strong>Authorized Redirect URI</strong> to: <code>{{.IssuerURL}}/callback</code></li>
        <li>Open <a href="/console">Console</a> &rarr; <strong>Connectors (IdPs)</strong> &rarr; select <strong>Google</strong>, <strong>GitHub</strong>, or <strong>Facebook</strong> and enter its Client ID &amp; Secret.</li>
        <li>To jump directly to Google from your app's "Sign in with Google" button, append <code>&amp;connector_id=google</code> to <code>/auth</code>.</li>
      </ol>
    </section>

    <section id="webhook-verify" class="doc-card">
      <h2>4. Protecting Backend APIs via Inbound Webhook (<code>/webhook/verify</code>)</h2>
      <p>Your backend services or reverse proxy (Nginx <code>auth_request</code>, Traefik <code>ForwardAuth</code>) can delegate full JWT verification, Redis blacklist check, Global Logout check, and per-service RBAC permission validation to <code>/webhook/verify</code>.</p>
      <h3>Express / Node.js Middleware</h3>
      <div class="code-wrap">
        <button class="copy-btn" onclick="copyCode(this)">Copy</button>
        <pre>export function requireAuth(requiredPermission = "") {
  return async (req, res, next) =&gt; {
    const qs = requiredPermission ? "?required_permission=" + encodeURIComponent(requiredPermission) : "";
    const r = await fetch("{{.IssuerURL}}/webhook/verify" + qs, {
      headers: { Authorization: req.headers.authorization || "" },
    });
    if (!r.ok) return res.status(r.status).json(await r.json());
    req.user = await r.json(); // { authenticated, user_id, email, groups, permissions }
    next();
  };
}</pre>
      </div>
      <h3>FastAPI (Python) Dependency</h3>
      <div class="code-wrap">
        <button class="copy-btn" onclick="copyCode(this)">Copy</button>
        <pre>import httpx
from fastapi import HTTPException, Request

async def require_auth(request: Request, required_permission: str = ""):
    async with httpx.AsyncClient() as client:
        r = await client.get(
            "{{.IssuerURL}}/webhook/verify",
            params={"required_permission": required_permission},
            headers={"Authorization": request.headers.get("Authorization", "")},
        )
    if r.status_code != 200:
        raise HTTPException(status_code=r.status_code, detail=r.json())
    return r.json()</pre>
      </div>
      <h3>Nginx <code>auth_request</code></h3>
      <div class="code-wrap">
        <button class="copy-btn" onclick="copyCode(this)">Copy</button>
        <pre>location = /_auth {
    internal;
    proxy_pass {{.IssuerURL}}/webhook/verify?required_permission=orders:read;
    proxy_pass_request_body off;
    proxy_set_header Content-Length "";
    proxy_set_header Authorization $http_authorization;
}
location /api/ {
    auth_request /_auth;
    auth_request_set $uid   $upstream_http_x_auth_user_id;
    auth_request_set $email $upstream_http_x_auth_email;
    auth_request_set $perms $upstream_http_x_auth_permissions;
    proxy_set_header X-Auth-User-ID     $uid;
    proxy_set_header X-Auth-Email       $email;
    proxy_set_header X-Auth-Permissions $perms;
    proxy_pass http://your-backend:8080;
}</pre>
      </div>
      <p><strong>Responses:</strong> <code>200 OK</code> (valid + headers <code>X-Auth-User-ID</code>, <code>X-Auth-Email</code>, <code>X-Auth-Permissions</code>), <code>401 Unauthorized</code> (invalid/expired/revoked), <code>403 Forbidden</code> (missing required permission/scope/audience).</p>
    </section>

    <section id="rbac-exchange" class="doc-card">
      <h2>5. Per-Service RBAC Permissions &amp; Token Exchange (RFC 8693)</h2>
      <p>Each registered Client/Service can restrict <code>allowed_grant_types</code>, <code>allowed_scopes</code>, <code>trusted_peers</code>, and define RBAC <code>permissions</code> (by <code>user_id</code>, <code>group:&lt;role&gt;</code>, or <code>*</code>). Resolved permissions are embedded into the JWT <code>permissions</code> claim.</p>
      <div class="code-wrap">
        <button class="copy-btn" onclick="copyCode(this)">Copy</button>
        <pre># Exchange a user's token at gateway-service for a delegated token targeting billing-service
curl -X POST "{{.IssuerURL}}/token" \
  -u "gateway-service:GATEWAY_SECRET" \
  -d "grant_type=urn:ietf:params:oauth:grant-type:token-exchange&amp;subject_token=USER_ACCESS_TOKEN&amp;audience=billing-service&amp;scope=openid+billing:read"</pre>
      </div>
    </section>

    <section id="revocation" class="doc-card">
      <h2>6. Token Revocation (RFC 7009), Introspection (RFC 7662) &amp; Global Logout</h2>
      <div class="code-wrap">
        <button class="copy-btn" onclick="copyCode(this)">Copy</button>
        <pre># Revoke an Access Token (blacklisted by jti in Redis until exp) or Refresh Token
curl -X POST "{{.IssuerURL}}/revoke" \
  -u "YOUR_CLIENT_ID:YOUR_CLIENT_SECRET" \
  -d "token=ACCESS_OR_REFRESH_TOKEN"

# Check live token status (checks signature + exp + Redis blacklist + global logout)
curl -X POST "{{.IssuerURL}}/introspect" \
  -u "YOUR_CLIENT_ID:YOUR_CLIENT_SECRET" \
  -d "token=ACCESS_TOKEN"

# Self-service Global Logout across all devices
curl -X POST "{{.IssuerURL}}/logout?all_devices=true" \
  -H "Authorization: Bearer ACCESS_TOKEN"</pre>
      </div>
    </section>

    <section id="outbound-webhooks" class="doc-card">
      <h2>7. Outbound Event Webhooks (HMAC-SHA256 Signed)</h2>
      <p>Subscribe your backend to real-time auth events: <code>auth.login.success</code>, <code>token.issued</code>, <code>token.revoked</code>, <code>session.global_logout</code>.</p>
      <div class="code-wrap">
        <button class="copy-btn" onclick="copyCode(this)">Copy</button>
        <pre>// Node.js HMAC-SHA256 verification for incoming webhook requests
import crypto from "crypto";

export function verifyAuthWebhook(req, secret) {
  const ts = req.headers["x-auth-timestamp"];
  const sig = req.headers["x-auth-signature"];
  const expected = "sha256=" + crypto
    .createHmac("sha256", secret)
    .update(`${ts}.${req.rawBody}`)
    .digest("hex");
  return crypto.timingSafeEqual(Buffer.from(expected), Buffer.from(sig || ""));
}</pre>
      </div>
    </section>

    <section id="device-flow" class="doc-card">
      <h2>8. Device Authorization Flow (RFC 8628 &mdash; CLI / IoT)</h2>
      <div class="code-wrap">
        <button class="copy-btn" onclick="copyCode(this)">Copy</button>
        <pre># 1. Request user_code &amp; device_code
curl -X POST "{{.IssuerURL}}/device/code" \
  -d "client_id=example-cli&amp;scope=openid+email+offline_access"

# 2. User opens {{.IssuerURL}}/device and enters user_code
# 3. CLI polls /token until approved
curl -X POST "{{.IssuerURL}}/token" \
  -d "grant_type=urn:ietf:params:oauth:grant-type:device_code&amp;client_id=example-cli&amp;device_code=DEVICE_CODE"</pre>
      </div>
    </section>

    <section id="mcp-ai" class="doc-card">
      <h2>9. Remote MCP Server for AI Agents (Zero Local Build)</h2>
      <p>Connect Antigravity, Cursor, or Claude Code directly to this server's Remote Streamable HTTP MCP endpoint so AI Agents can automatically register clients, sync app roles &amp; permissions (<code>configure_service_permissions</code>), register webhooks, and generate code snippets:</p>
      <div class="code-wrap">
        <button class="copy-btn" onclick="copyCode(this)">Copy</button>
        <pre>{
  "mcpServers": {
    "aegis-auth": {
      "url": "{{.IssuerURL}}/mcp",
      "headers": {
        "Authorization": "Bearer YOUR_ADMIN_TOKEN"
      }
    }
  }
}</pre>
      </div>
    </section>
  </main>
</div>

<script>
function copyCode(btn) {
  const text = btn.parentElement.querySelector("pre").innerText;
  navigator.clipboard.writeText(text).then(() => {
    const old = btn.textContent;
    btn.textContent = "Copied!";
    setTimeout(() => { btn.textContent = old; }, 1600);
  });
}
</script>
</body>
</html>`))
