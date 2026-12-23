package httpadapter

import "html/template"

var pageTemplates = template.Must(template.New("pages").Parse(`
{{define "base_start"}}<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta http-equiv="X-UA-Compatible" content="IE=edge,chrome=1">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>{{.IssuerName}} — Identity</title>
  <style>
    /* Swiss-Editorial White / Pitch Black (#0a0a0b) / Signal Crimson (#E10613) */
    * { box-sizing: border-box; }
    html, body {
      margin: 0;
      padding: 0;
      min-height: 100vh;
      font-family: "Inter", -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif;
      background-color: #fafafa;
      background-image: radial-gradient(rgba(10, 10, 11, 0.11) 1px, transparent 1px);
      background-size: 20px 20px;
      color: #0a0a0b;
      -webkit-font-smoothing: antialiased;
    }
    .theme-navbar {
      background-color: #ffffff;
      border-bottom: 1px solid #e5e5e5;
      height: 56px;
      display: flex;
      align-items: center;
      justify-content: space-between;
      padding: 0 24px;
    }
    .theme-navbar__logo-wrap {
      display: flex;
      align-items: center;
      gap: 10px;
      text-decoration: none;
      color: #0a0a0b;
      font-size: 14px;
      font-weight: 800;
      letter-spacing: -0.02em;
    }
    .theme-navbar__mark {
      width: 22px;
      height: 22px;
      background-color: #E10613;
      color: #ffffff;
      display: inline-flex;
      align-items: center;
      justify-content: center;
      font-size: 11px;
      font-weight: 900;
      letter-spacing: 0;
    }
    .theme-navbar__tag {
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: 10px;
      font-weight: 700;
      text-transform: uppercase;
      letter-spacing: 0.14em;
      color: #737373;
    }
    .dex-container {
      max-width: 460px;
      margin: 56px auto;
      padding: 0 16px;
    }
    .theme-panel {
      background-color: #ffffff;
      border: 1px solid #d4d4d4;
      border-top: 3px solid #E10613;
      box-shadow: 0 18px 40px rgba(10, 10, 11, 0.06);
      padding: 32px 32px 28px;
      text-align: left;
    }
    .theme-eyebrow {
      display: inline-flex;
      align-items: center;
      gap: 6px;
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: 10px;
      font-weight: 700;
      text-transform: uppercase;
      letter-spacing: 0.18em;
      color: #E10613;
      margin-bottom: 10px;
    }
    .theme-eyebrow::before {
      content: "";
      display: inline-block;
      width: 6px;
      height: 6px;
      background-color: #E10613;
    }
    .theme-heading {
      font-size: 24px;
      font-weight: 800;
      letter-spacing: -0.03em;
      margin: 0 0 8px;
      color: #0a0a0b;
    }
    .theme-subtitle {
      font-size: 13px;
      color: #525252;
      margin: 0 0 24px;
      line-height: 1.55;
    }
    .theme-subtitle code {
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: 12px;
      background: #f5f5f5;
      border: 1px solid #e5e5e5;
      padding: 1px 6px;
      color: #0a0a0b;
    }
    .theme-form-row {
      margin-bottom: 14px;
      text-align: left;
    }
    .theme-form-label {
      display: block;
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: 11px;
      font-weight: 700;
      text-transform: uppercase;
      letter-spacing: 0.08em;
      color: #525252;
      margin-bottom: 6px;
    }
    .theme-form-input {
      width: 100%;
      height: 40px;
      padding: 8px 12px;
      font-size: 13px;
      color: #0a0a0b;
      background-color: #ffffff;
      border: 1px solid #d4d4d4;
      border-radius: 0;
      outline: none;
      transition: border-color 0.15s ease;
    }
    .theme-form-input:focus {
      border-color: #E10613;
    }
    .dex-btn {
      display: flex;
      align-items: center;
      width: 100%;
      min-height: 42px;
      margin-bottom: 10px;
      padding: 0;
      border-radius: 0;
      border: 1px solid #d4d4d4;
      background-color: #ffffff;
      color: #0a0a0b;
      font-size: 12px;
      font-weight: 700;
      text-transform: uppercase;
      letter-spacing: 0.08em;
      text-decoration: none;
      cursor: pointer;
      transition: background-color 0.15s ease, border-color 0.15s ease, color 0.15s ease;
    }
    .dex-btn:hover {
      border-color: #0a0a0b;
      background-color: #fafafa;
    }
    .dex-btn-icon {
      width: 42px;
      height: 42px;
      display: flex;
      align-items: center;
      justify-content: center;
      background-color: #fafafa;
      border-right: 1px solid #e5e5e5;
      flex-shrink: 0;
    }
    .dex-btn-text {
      flex: 1;
      text-align: center;
      padding: 10px 14px;
    }
    .dex-btn--primary {
      background-color: #0a0a0b;
      border-color: #0a0a0b;
      color: #ffffff;
      justify-content: center;
      padding: 11px 16px;
    }
    .dex-btn--primary:hover {
      background-color: #E10613;
      border-color: #E10613;
      color: #ffffff;
    }
    .dex-btn--success {
      background-color: #E10613;
      border-color: #E10613;
      color: #ffffff;
      justify-content: center;
      padding: 11px 16px;
    }
    .dex-btn--success:hover {
      background-color: #0a0a0b;
      border-color: #0a0a0b;
      color: #ffffff;
    }
    .dex-btn--cancel {
      background-color: #ffffff;
      border-color: #d4d4d4;
      color: #525252;
      justify-content: center;
      padding: 11px 16px;
    }
    .dex-btn--cancel:hover {
      border-color: #0a0a0b;
      color: #0a0a0b;
      background-color: #fafafa;
    }
    .dex-error-box {
      background-color: #fef2f2;
      border-left: 3px solid #E10613;
      color: #991b1b;
      padding: 12px 14px;
      margin-bottom: 18px;
      font-size: 13px;
      text-align: left;
      line-height: 1.5;
    }
    .dex-list {
      list-style: none;
      padding: 0;
      margin: 0 0 24px;
      text-align: left;
      border: 1px solid #e5e5e5;
      background: #fafafa;
    }
    .dex-list li {
      padding: 11px 14px;
      border-bottom: 1px solid #e5e5e5;
      font-size: 13px;
      display: flex;
      align-items: center;
      gap: 10px;
      color: #171717;
    }
    .dex-list li:last-child { border-bottom: none; }
    .dex-list code {
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: 11px;
      background: #ffffff;
      border: 1px solid #e5e5e5;
      padding: 1px 5px;
      color: #0a0a0b;
    }
    .dex-check {
      color: #E10613;
      font-weight: 800;
      font-size: 13px;
    }
    .dex-oob-code {
      display: block;
      padding: 14px;
      background-color: #0a0a0b;
      color: #ffffff;
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: 13px;
      word-break: break-all;
      margin-bottom: 16px;
    }
    .dex-success-icon {
      width: 44px;
      height: 44px;
      margin-bottom: 14px;
      background-color: #0a0a0b;
      color: #ffffff;
      display: flex;
      align-items: center;
      justify-content: center;
      font-size: 20px;
      font-weight: 800;
    }
    .dex-footer {
      margin-top: 16px;
      display: flex;
      justify-content: space-between;
      align-items: center;
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: 10px;
      text-transform: uppercase;
      letter-spacing: 0.1em;
      color: #737373;
    }
  </style>
</head>
<body>
  <div class="theme-navbar">
    <div class="theme-navbar__logo-wrap">
      <span class="theme-navbar__mark">C</span>
      <span>{{.IssuerName}}</span>
    </div>
    <span class="theme-navbar__tag">OIDC · OAuth 2.0</span>
  </div>
  <div class="dex-container">
    <div class="theme-panel">
{{end}}

{{define "base_end"}}
    </div>
    <div class="dex-footer">
      <span>{{.IssuerName}}</span>
      <span>OpenID Connect &middot; OAuth 2.0</span>
    </div>
  </div>
</body>
</html>
{{end}}

{{define "connector_icon"}}
  {{if eq .Type "google"}}
    <svg width="18" height="18" viewBox="0 0 48 48"><path fill="#EA4335" d="M24 9.5c3.54 0 6.71 1.22 9.21 3.6l6.85-6.85C35.9 2.38 30.47 0 24 0 14.62 0 6.51 5.38 2.56 13.22l7.98 6.19C12.43 13.72 17.74 9.5 24 9.5z"/><path fill="#4285F4" d="M46.98 24.55c0-1.57-.15-3.09-.38-4.55H24v9.02h12.94c-.58 2.96-2.26 5.48-4.78 7.18l7.73 6c4.51-4.18 7.09-10.36 7.09-17.65z"/><path fill="#FBBC05" d="M10.53 28.59c-.48-1.45-.76-2.99-.76-4.59s.27-3.14.76-4.59l-7.98-6.19C.92 16.46 0 20.12 0 24c0 3.88.92 7.54 2.56 10.78l7.97-6.19z"/><path fill="#34A853" d="M24 48c6.48 0 11.93-2.13 15.89-5.81l-7.73-6c-2.15 1.45-4.92 2.3-8.16 2.3-6.26 0-11.57-4.22-13.47-9.91l-7.98 6.19C6.51 42.62 14.62 48 24 48z"/></svg>
  {{else if eq .Type "github"}}
    <svg width="18" height="18" viewBox="0 0 24 24" fill="#0a0a0b"><path d="M12 .5C5.65.5.5 5.65.5 12c0 5.08 3.29 9.39 7.86 10.91.58.11.79-.25.79-.56 0-.28-.01-1.02-.02-2-3.2.7-3.88-1.54-3.88-1.54-.52-1.33-1.28-1.68-1.28-1.68-1.05-.72.08-.7.08-.7 1.16.08 1.77 1.19 1.77 1.19 1.03 1.76 2.7 1.25 3.36.96.1-.75.4-1.25.73-1.54-2.55-.29-5.24-1.28-5.24-5.69 0-1.26.45-2.28 1.19-3.09-.12-.29-.52-1.46.11-3.05 0 0 .97-.31 3.18 1.18a11.06 11.06 0 0 1 5.8 0c2.21-1.49 3.18-1.18 3.18-1.18.63 1.59.23 2.76.11 3.05.74.81 1.19 1.83 1.19 3.09 0 4.42-2.69 5.39-5.26 5.68.41.36.78 1.06.78 2.14 0 1.54-.01 2.79-.01 3.17 0 .31.21.67.8.56A11.51 11.51 0 0 0 23.5 12C23.5 5.65 18.35.5 12 .5z"/></svg>
  {{else if eq .Type "facebook"}}
    <svg width="18" height="18" viewBox="0 0 24 24" fill="#1877F2"><path d="M24 12.073C24 5.405 18.627 0 12 0S0 5.405 0 12.073C0 18.1 4.388 23.094 10.125 24v-8.437H7.078v-3.49h3.047V9.41c0-3.025 1.792-4.697 4.533-4.697 1.312 0 2.686.236 2.686.236v2.971H15.83c-1.491 0-1.956.93-1.956 1.886v2.267h3.328l-.532 3.49h-2.796V24C19.612 23.094 24 18.1 24 12.073z"/></svg>
  {{else if eq .Type "local"}}
    <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="#0a0a0b" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="4" width="20" height="16"/><path d="m22 7-8.97 5.7a1.94 1.94 0 0 1-2.06 0L2 7"/></svg>
  {{else}}
    <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="#E10613" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><path d="M2 12h20"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/></svg>
  {{end}}
{{end}}

{{define "login_chooser"}}
{{template "base_start" .}}
  <div class="theme-eyebrow">Identity Verification</div>
  <h2 class="theme-heading">Sign in to {{.IssuerName}}</h2>
  <p class="theme-subtitle">Select an identity provider to continue.</p>
  {{range .Connectors}}
    <a class="dex-btn" href="/auth/{{.ID}}?req={{$.ReqID}}">
      <span class="dex-btn-icon">{{template "connector_icon" .}}</span>
      <span class="dex-btn-text">Continue with {{.Name}}</span>
    </a>
  {{end}}
{{template "base_end"}}
{{end}}

{{define "password_login"}}
{{template "base_start" .}}
  <div class="theme-eyebrow">Credentials</div>
  <h2 class="theme-heading">Sign in to Your Account</h2>
  <p class="theme-subtitle">Authenticate via <strong>{{.ConnectorName}}</strong></p>
  {{if .Invalid}}
    <div class="dex-error-box">Invalid email address or password.</div>
  {{end}}
  <form method="post" action="/auth/{{.ConnectorID}}?req={{.ReqID}}">
    <div class="theme-form-row">
      <label class="theme-form-label" for="login">Email Address</label>
      <input class="theme-form-input" id="login" name="login" type="text" autocomplete="username" placeholder="you@example.com" value="{{.Username}}" required autofocus>
    </div>
    <div class="theme-form-row">
      <label class="theme-form-label" for="password">Password</label>
      <input class="theme-form-input" id="password" name="password" type="password" autocomplete="current-password" placeholder="••••••••" required>
    </div>
    <button class="dex-btn dex-btn--primary" type="submit" style="margin-top:18px">Sign In</button>
  </form>
{{template "base_end"}}
{{end}}

{{define "approval"}}
{{template "base_start" .}}
  <div class="theme-eyebrow">Authorization Request</div>
  <h2 class="theme-heading">Grant Access</h2>
  <p class="theme-subtitle"><strong>{{.ClientName}}</strong> is requesting access to your account <code>{{.Username}}</code>:</p>
  <ul class="dex-list">
    {{range .Scopes}}
      <li>
        <span class="dex-check">&#10003;</span>
        <span>
          {{if eq . "openid"}}Verify your identity <code>openid</code>
          {{else if eq . "email"}}View your email address <code>email</code>
          {{else if eq . "profile"}}View your basic profile info <code>profile</code>
          {{else if eq . "groups"}}View your group memberships <code>groups</code>
          {{else if eq . "offline_access"}}Maintain offline access <code>offline_access</code>
          {{else}}Access scope <code>{{.}}</code>{{end}}
        </span>
      </li>
    {{end}}
  </ul>
  <form method="post" action="/approval">
    <input type="hidden" name="req" value="{{.ReqID}}">
    <button class="dex-btn dex-btn--success" type="submit" name="approval" value="approve">Grant Access</button>
    <button class="dex-btn dex-btn--cancel" type="submit" name="approval" value="rejected">Cancel</button>
  </form>
{{template "base_end"}}
{{end}}

{{define "oob"}}
{{template "base_start" .}}
  <div class="theme-eyebrow">Authorization Code</div>
  <h2 class="theme-heading">Login Successful</h2>
  <p class="theme-subtitle">Copy this code and paste it back into your application:</p>
  <code class="dex-oob-code">{{.Code}}</code>
{{template "base_end"}}
{{end}}

{{define "device_verify"}}
{{template "base_start" .}}
  <div class="theme-eyebrow">Device Flow</div>
  <h2 class="theme-heading">Authorize Device</h2>
  <p class="theme-subtitle">Enter the code displayed on your device to sign in to {{.IssuerName}}.</p>
  {{if .Invalid}}
    <div class="dex-error-box">Invalid or expired user code. Please try again.</div>
  {{end}}
  <form method="post" action="/device">
    <div class="theme-form-row">
      <label class="theme-form-label" for="user_code">User Code</label>
      <input class="theme-form-input" id="user_code" name="user_code" type="text" placeholder="ABCD-EFGH" value="{{.UserCode}}" style="text-transform:uppercase;letter-spacing:0.16em;text-align:center;font-family:ui-monospace,monospace;font-size:16px" required autofocus>
    </div>
    <button class="dex-btn dex-btn--primary" type="submit" style="margin-top:16px">Continue</button>
  </form>
{{template "base_end"}}
{{end}}

{{define "device_success"}}
{{template "base_start" .}}
  <div class="dex-success-icon">&#10003;</div>
  <div class="theme-eyebrow">Authorized</div>
  <h2 class="theme-heading">Login Successful</h2>
  <p class="theme-subtitle">Your device has been authorized. You may close this window and return to your application.</p>
{{template "base_end"}}
{{end}}

{{define "error"}}
{{template "base_start" .}}
  <div class="theme-eyebrow">Error</div>
  <h2 class="theme-heading">Authentication Error</h2>
  <div class="dex-error-box"><strong>{{.Code}}</strong>: {{.Description}}</div>
  <a class="dex-btn dex-btn--cancel" href="/console">Back to Console</a>
{{template "base_end"}}
{{end}}
`))
