package httpadapter

import "html/template"

var pageTemplates = template.Must(template.New("pages").Parse(`
{{define "base_start"}}<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{{.IssuerName}}</title>
  <style>
    :root {
      --bg: #050811;
      --surface: rgba(13, 20, 36, 0.76);
      --border: rgba(255, 255, 255, 0.09);
      --border-hi: rgba(147, 197, 253, 0.35);
      --text: #f1f5f9;
      --muted: #94a3b8;
      --accent: #6366f1;
      --accent-2: #06b6d4;
      --danger: #f43f5e;
      --success: #10b981;
    }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      min-height: 100vh;
      display: flex;
      align-items: center;
      justify-content: center;
      padding: 1.5rem;
      font-family: "Inter", system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
      color: var(--text);
      background: var(--bg);
      overflow-x: hidden;
      position: relative;
    }
    /* Cinematic ambient aurora + fine architectural grid */
    body::before {
      content: "";
      position: fixed;
      inset: 0;
      background:
        radial-gradient(60% 50% at 20% 15%, rgba(99, 102, 241, 0.24), transparent 65%),
        radial-gradient(50% 45% at 85% 80%, rgba(6, 182, 212, 0.18), transparent 65%),
        radial-gradient(40% 35% at 50% 50%, rgba(139, 92, 246, 0.10), transparent 70%);
      pointer-events: none;
      z-index: 0;
    }
    body::after {
      content: "";
      position: fixed;
      inset: 0;
      background-image: radial-gradient(rgba(255, 255, 255, 0.06) 1px, transparent 1px);
      background-size: 28px 28px;
      mask-image: radial-gradient(ellipse at center, black 35%, transparent 80%);
      pointer-events: none;
      z-index: 0;
    }
    @keyframes fadeUp {
      from { opacity: 0; transform: translateY(14px) scale(0.985); }
      to   { opacity: 1; transform: translateY(0) scale(1); }
    }
    .card {
      position: relative;
      z-index: 1;
      width: 100%;
      max-width: 430px;
      padding: 2.25rem 2rem 2rem;
      border-radius: 20px;
      background: var(--surface);
      backdrop-filter: blur(24px);
      -webkit-backdrop-filter: blur(24px);
      border: 1px solid var(--border);
      box-shadow:
        0 24px 64px rgba(0, 0, 0, 0.55),
        inset 0 1px 0 rgba(255, 255, 255, 0.10);
      animation: fadeUp 0.45s cubic-bezier(0.16, 1, 0.3, 1) both;
    }
    .brand {
      display: flex;
      align-items: center;
      gap: 0.65rem;
      margin-bottom: 1.5rem;
    }
    .brand-icon {
      width: 38px;
      height: 38px;
      border-radius: 11px;
      background: linear-gradient(135deg, var(--accent), var(--accent-2));
      display: grid;
      place-items: center;
      box-shadow: 0 8px 24px rgba(99, 102, 241, 0.35);
      flex-shrink: 0;
    }
    .brand-name {
      font-size: 0.95rem;
      font-weight: 700;
      letter-spacing: 0.02em;
      color: #e2e8f0;
    }
    .brand-tag {
      font-size: 0.72rem;
      color: var(--muted);
      display: block;
      margin-top: 1px;
    }
    h1 {
      margin: 0 0 0.45rem;
      font-size: 1.45rem;
      font-weight: 700;
      letter-spacing: -0.02em;
      background: linear-gradient(180deg, #ffffff 20%, #cbd5e1 100%);
      -webkit-background-clip: text;
      -webkit-text-fill-color: transparent;
    }
    p.sub {
      margin: 0 0 1.5rem;
      font-size: 0.9rem;
      line-height: 1.5;
      color: var(--muted);
    }
    label {
      display: block;
      font-size: 0.8rem;
      font-weight: 600;
      letter-spacing: 0.02em;
      color: #cbd5e1;
      margin-bottom: 0.4rem;
    }
    input[type=text], input[type=password] {
      width: 100%;
      padding: 0.75rem 0.9rem;
      margin-bottom: 1.05rem;
      border-radius: 12px;
      border: 1px solid var(--border);
      background: rgba(5, 8, 17, 0.65);
      color: var(--text);
      font-size: 0.94rem;
      outline: none;
      transition: border-color 0.2s, box-shadow 0.2s, background 0.2s;
    }
    input[type=text]:focus, input[type=password]:focus {
      border-color: var(--border-hi);
      box-shadow: 0 0 0 3px rgba(99, 102, 241, 0.2);
      background: rgba(5, 8, 17, 0.9);
    }
    .btn {
      display: flex;
      align-items: center;
      justify-content: center;
      gap: 0.55rem;
      width: 100%;
      padding: 0.8rem 1.1rem;
      margin-bottom: 0.7rem;
      border-radius: 12px;
      border: 1px solid rgba(255, 255, 255, 0.12);
      background: linear-gradient(135deg, var(--accent), #4f46e5);
      color: #ffffff;
      font-size: 0.93rem;
      font-weight: 600;
      text-decoration: none;
      cursor: pointer;
      transition: transform 0.18s ease, box-shadow 0.2s ease, filter 0.2s ease;
      box-shadow: 0 8px 24px rgba(79, 70, 229, 0.32);
    }
    .btn:hover {
      transform: translateY(-1px);
      filter: brightness(1.08);
      box-shadow: 0 12px 28px rgba(79, 70, 229, 0.45);
    }
    .btn:active { transform: translateY(0); }
    .btn.provider {
      background: rgba(255, 255, 255, 0.04);
      border: 1px solid var(--border);
      box-shadow: none;
      justify-content: space-between;
      padding: 0.85rem 1.1rem;
    }
    .btn.provider:hover {
      background: rgba(255, 255, 255, 0.08);
      border-color: var(--border-hi);
      box-shadow: 0 8px 24px rgba(0, 0, 0, 0.25);
    }
    .btn.secondary {
      background: rgba(255, 255, 255, 0.04);
      color: #cbd5e1;
      border-color: var(--border);
      box-shadow: none;
    }
    .btn.secondary:hover { background: rgba(255, 255, 255, 0.08); }
    .arrow { color: var(--muted); font-size: 1rem; }
    .err {
      background: rgba(244, 63, 94, 0.12);
      border: 1px solid rgba(244, 63, 94, 0.35);
      color: #fda4af;
      padding: 0.78rem 0.95rem;
      border-radius: 12px;
      margin-bottom: 1.1rem;
      font-size: 0.87rem;
      line-height: 1.45;
    }
    .scopes {
      display: flex;
      flex-wrap: wrap;
      gap: 0.45rem;
      margin: 0.25rem 0 1.5rem;
      padding: 0;
      list-style: none;
    }
    .scopes li {
      font-size: 0.78rem;
      font-family: ui-monospace, Consolas, monospace;
      padding: 0.32rem 0.65rem;
      border-radius: 999px;
      background: rgba(99, 102, 241, 0.14);
      border: 1px solid rgba(99, 102, 241, 0.32);
      color: #c7d2fe;
    }
    code.oob {
      display: block;
      padding: 1rem;
      background: rgba(5, 8, 17, 0.8);
      border: 1px solid var(--border-hi);
      border-radius: 12px;
      font-family: ui-monospace, Consolas, monospace;
      font-size: 0.92rem;
      color: #67e8f9;
      word-break: break-all;
      text-align: center;
      letter-spacing: 0.04em;
    }
    .success-badge {
      width: 52px;
      height: 52px;
      border-radius: 16px;
      background: rgba(16, 185, 129, 0.14);
      border: 1px solid rgba(16, 185, 129, 0.35);
      color: #34d399;
      display: grid;
      place-items: center;
      font-size: 1.5rem;
      margin-bottom: 1rem;
    }
    .foot {
      margin-top: 1.25rem;
      padding-top: 1rem;
      border-top: 1px solid rgba(255, 255, 255, 0.06);
      font-size: 0.75rem;
      color: #64748b;
      display: flex;
      justify-content: space-between;
      align-items: center;
    }
  </style>
</head>
<body>
  <div class="card">
    <div class="brand">
      <div class="brand-icon">
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="white" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/>
          <path d="M9 12l2 2 4-4"/>
        </svg>
      </div>
      <div>
        <span class="brand-name">{{.IssuerName}}</span>
        <span class="brand-tag">Secured OpenID Connect Identity</span>
      </div>
    </div>
{{end}}

{{define "base_end"}}
    <div class="foot">
      <span>OAuth 2.0 &middot; OIDC &middot; PKCE</span>
      <span>RS256 Encrypted</span>
    </div>
  </div>
</body>
</html>
{{end}}

{{define "login_chooser"}}
{{template "base_start" .}}
  <h1>Sign in to continue</h1>
  <p class="sub">Select your preferred identity provider to authenticate securely.</p>
  {{range .Connectors}}
    <a class="btn provider" href="/auth/{{.ID}}?req={{$.ReqID}}">
      <span>Continue with {{.Name}}</span>
      <span class="arrow">&rarr;</span>
    </a>
  {{end}}
{{template "base_end"}}
{{end}}

{{define "password_login"}}
{{template "base_start" .}}
  <h1>Welcome back</h1>
  <p class="sub">Sign in using <strong>{{.ConnectorName}}</strong></p>
  {{if .Invalid}}
    <div class="err">Invalid email address or password. Please verify your credentials and try again.</div>
  {{end}}
  <form method="post" action="/auth/{{.ConnectorID}}?req={{.ReqID}}">
    <label for="login">Email address</label>
    <input id="login" name="login" type="text" autocomplete="username" placeholder="you@company.com" value="{{.Username}}" required autofocus>
    <label for="password">Password</label>
    <input id="password" name="password" type="password" autocomplete="current-password" placeholder="&bull;&bull;&bull;&bull;&bull;&bull;&bull;&bull;" required>
    <button class="btn" type="submit">Sign In &rarr;</button>
  </form>
{{template "base_end"}}
{{end}}

{{define "approval"}}
{{template "base_start" .}}
  <h1>Authorize access</h1>
  <p class="sub"><strong>{{.ClientName}}</strong> is requesting permission to access your account (<code>{{.Username}}</code>) with these scopes:</p>
  <ul class="scopes">
    {{range .Scopes}}<li>{{.}}</li>{{end}}
  </ul>
  <form method="post" action="/approval">
    <input type="hidden" name="req" value="{{.ReqID}}">
    <button class="btn" type="submit" name="approval" value="approve">Allow Access</button>
    <button class="btn secondary" type="submit" name="approval" value="rejected">Cancel</button>
  </form>
{{template "base_end"}}
{{end}}

{{define "oob"}}
{{template "base_start" .}}
  <h1>Authorization Code</h1>
  <p class="sub">Copy this one-time verification code and paste it back into your CLI application:</p>
  <code class="oob">{{.Code}}</code>
{{template "base_end"}}
{{end}}

{{define "device_verify"}}
{{template "base_start" .}}
  <h1>Authorize device</h1>
  <p class="sub">Enter the verification code shown on your terminal or device screen.</p>
  {{if .Invalid}}
    <div class="err">Invalid or expired device code. Please double-check and try again.</div>
  {{end}}
  <form method="post" action="/device">
    <label for="user_code">Verification Code</label>
    <input id="user_code" name="user_code" type="text" placeholder="ABCD-EFGH" value="{{.UserCode}}" style="text-transform:uppercase;letter-spacing:0.12em;text-align:center;font-family:ui-monospace,monospace;font-size:1.1rem" required autofocus>
    <button class="btn" type="submit">Continue &rarr;</button>
  </form>
{{template "base_end"}}
{{end}}

{{define "device_success"}}
{{template "base_start" .}}
  <div class="success-badge">&#10003;</div>
  <h1>Device authorized</h1>
  <p class="sub">Authentication succeeded. You can safely close this tab and return to your device.</p>
{{template "base_end"}}
{{end}}

{{define "error"}}
{{template "base_start" .}}
  <h1>Unable to complete request</h1>
  <div class="err"><strong>{{.Code}}</strong> &mdash; {{.Description}}</div>
  <a class="btn secondary" href="/console">Return to Console</a>
{{template "base_end"}}
{{end}}
`))
