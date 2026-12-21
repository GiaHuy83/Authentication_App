package httpadapter

import "html/template"

var pageTemplates = template.Must(template.New("pages").Parse(`
{{define "base_start"}}<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta http-equiv="X-UA-Compatible" content="IE=edge,chrome=1">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>{{.IssuerName}}</title>
  <style>
    /* Classic Dex (dexidp/dex) clean light theme */
    * { box-sizing: border-box; }
    html, body {
      margin: 0;
      padding: 0;
      min-height: 100vh;
      font-family: "Source Sans Pro", "Segoe UI", -apple-system, BlinkMacSystemFont, Roboto, Helvetica, Arial, sans-serif;
      background-color: #efefef;
      color: #333333;
      -webkit-font-smoothing: antialiased;
    }
    .theme-navbar {
      background-color: #ffffff;
      border-bottom: 1px solid #e0e0e0;
      box-shadow: 0 2px 4px rgba(0, 0, 0, 0.04);
      height: 56px;
      display: flex;
      align-items: center;
      justify-content: center;
      padding: 0 20px;
    }
    .theme-navbar__logo-wrap {
      display: flex;
      align-items: center;
      gap: 10px;
      text-decoration: none;
      color: #333333;
      font-size: 18px;
      font-weight: 600;
      letter-spacing: -0.01em;
    }
    .dex-container {
      max-width: 500px;
      margin: 48px auto;
      padding: 0 16px;
    }
    .theme-panel {
      background-color: #ffffff;
      border: 1px solid #dedede;
      border-radius: 4px;
      box-shadow: 0 5px 15px rgba(0, 0, 0, 0.08);
      padding: 32px 36px;
      text-align: center;
    }
    .theme-heading {
      font-size: 22px;
      font-weight: 500;
      margin: 0 0 8px;
      color: #222222;
    }
    .theme-subtitle {
      font-size: 14px;
      color: #666666;
      margin: 0 0 24px;
      line-height: 1.5;
    }
    .theme-form-row {
      margin-bottom: 14px;
      text-align: left;
    }
    .theme-form-label {
      display: block;
      font-size: 13px;
      font-weight: 600;
      color: #444444;
      margin-bottom: 6px;
    }
    .theme-form-input {
      width: 100%;
      height: 40px;
      padding: 8px 12px;
      font-size: 14px;
      color: #333333;
      background-color: #ffffff;
      border: 1px solid #cccccc;
      border-radius: 4px;
      outline: none;
      transition: border-color 0.15s ease, box-shadow 0.15s ease;
    }
    .theme-form-input:focus {
      border-color: #3399ff;
      box-shadow: 0 0 0 2px rgba(51, 153, 255, 0.2);
    }
    /* Iconic Dex connector button with left icon divider */
    .dex-btn {
      display: flex;
      align-items: center;
      width: 100%;
      min-height: 44px;
      margin-bottom: 12px;
      padding: 0;
      border-radius: 4px;
      border: 1px solid #cccccc;
      background-color: #ffffff;
      color: #333333;
      font-size: 15px;
      font-weight: 600;
      text-decoration: none;
      cursor: pointer;
      overflow: hidden;
      box-shadow: 0 1px 2px rgba(0, 0, 0, 0.06);
      transition: background-color 0.15s ease, border-color 0.15s ease, box-shadow 0.15s ease;
    }
    .dex-btn:hover {
      background-color: #f7f9fc;
      border-color: #aaaaaa;
      box-shadow: 0 2px 5px rgba(0, 0, 0, 0.1);
    }
    .dex-btn-icon {
      width: 44px;
      height: 44px;
      display: flex;
      align-items: center;
      justify-content: center;
      background-color: #f7f7f7;
      border-right: 1px solid #e0e0e0;
      flex-shrink: 0;
    }
    .dex-btn-text {
      flex: 1;
      text-align: center;
      padding: 10px 16px;
    }
    .dex-btn--primary {
      background-color: #3399ff;
      border-color: #2684e5;
      color: #ffffff;
      justify-content: center;
      padding: 10px 16px;
    }
    .dex-btn--primary:hover {
      background-color: #2186eb;
      border-color: #1a73cc;
      color: #ffffff;
    }
    .dex-btn--success {
      background-color: #4caf50;
      border-color: #43a047;
      color: #ffffff;
      justify-content: center;
      padding: 10px 16px;
    }
    .dex-btn--success:hover {
      background-color: #43a047;
      border-color: #388e3c;
    }
    .dex-btn--cancel {
      background-color: #f5f5f5;
      border-color: #cccccc;
      color: #555555;
      justify-content: center;
      padding: 10px 16px;
    }
    .dex-btn--cancel:hover {
      background-color: #eaeaea;
      color: #222222;
    }
    .dex-error-box {
      background-color: #fcebea;
      border: 1px solid #f5c6cb;
      color: #a94442;
      border-radius: 4px;
      padding: 12px 14px;
      margin-bottom: 18px;
      font-size: 14px;
      text-align: left;
      line-height: 1.45;
    }
    .dex-list {
      list-style: none;
      padding: 0;
      margin: 0 0 24px;
      text-align: left;
      border: 1px solid #e6e6e6;
      border-radius: 4px;
      background: #fafafa;
    }
    .dex-list li {
      padding: 10px 14px;
      border-bottom: 1px solid #eaeaea;
      font-size: 14px;
      display: flex;
      align-items: center;
      gap: 10px;
      color: #333333;
    }
    .dex-list li:last-child { border-bottom: none; }
    .dex-check {
      color: #4caf50;
      font-weight: 700;
      font-size: 15px;
    }
    .dex-oob-code {
      display: block;
      padding: 14px;
      background-color: #f4f6f8;
      border: 1px solid #d0d7de;
      border-radius: 4px;
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: 14px;
      color: #1f2328;
      word-break: break-all;
      margin-bottom: 16px;
    }
    .dex-success-icon {
      width: 48px;
      height: 48px;
      margin: 0 auto 14px;
      border-radius: 50%;
      background-color: #e8f5e9;
      color: #2e7d32;
      display: flex;
      align-items: center;
      justify-content: center;
      font-size: 24px;
      font-weight: 700;
    }
    .dex-footer {
      margin-top: 18px;
      text-align: center;
      font-size: 12px;
      color: #888888;
    }
  </style>
</head>
<body>
  <div class="theme-navbar">
    <div class="theme-navbar__logo-wrap">
      <!-- Geometric Dex-inspired hexagon logo -->
      <svg width="26" height="26" viewBox="0 0 32 32" fill="none" xmlns="http://www.w3.org/2000/svg">
        <polygon points="16,2 29,9.5 29,22.5 16,30 3,22.5 3,9.5" fill="#3399ff"/>
        <polygon points="16,7 24,11.6 24,20.4 16,25 8,20.4 8,11.6" fill="#ffffff" fill-opacity="0.22"/>
        <path d="M12 16.5L15 19.5L21 13" stroke="#ffffff" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round"/>
      </svg>
      <span>{{.IssuerName}}</span>
    </div>
  </div>
  <div class="dex-container">
    <div class="theme-panel">
{{end}}

{{define "base_end"}}
    </div>
    <div class="dex-footer">
      Powered by {{.IssuerName}} &middot; OpenID Connect &amp; OAuth 2.0
    </div>
  </div>
</body>
</html>
{{end}}

{{define "connector_icon"}}
  {{if eq .Type "google"}}
    <svg width="20" height="20" viewBox="0 0 48 48"><path fill="#EA4335" d="M24 9.5c3.54 0 6.71 1.22 9.21 3.6l6.85-6.85C35.9 2.38 30.47 0 24 0 14.62 0 6.51 5.38 2.56 13.22l7.98 6.19C12.43 13.72 17.74 9.5 24 9.5z"/><path fill="#4285F4" d="M46.98 24.55c0-1.57-.15-3.09-.38-4.55H24v9.02h12.94c-.58 2.96-2.26 5.48-4.78 7.18l7.73 6c4.51-4.18 7.09-10.36 7.09-17.65z"/><path fill="#FBBC05" d="M10.53 28.59c-.48-1.45-.76-2.99-.76-4.59s.27-3.14.76-4.59l-7.98-6.19C.92 16.46 0 20.12 0 24c0 3.88.92 7.54 2.56 10.78l7.97-6.19z"/><path fill="#34A853" d="M24 48c6.48 0 11.93-2.13 15.89-5.81l-7.73-6c-2.15 1.45-4.92 2.3-8.16 2.3-6.26 0-11.57-4.22-13.47-9.91l-7.98 6.19C6.51 42.62 14.62 48 24 48z"/></svg>
  {{else if eq .Type "github"}}
    <svg width="20" height="20" viewBox="0 0 24 24" fill="#24292f"><path d="M12 .5C5.65.5.5 5.65.5 12c0 5.08 3.29 9.39 7.86 10.91.58.11.79-.25.79-.56 0-.28-.01-1.02-.02-2-3.2.7-3.88-1.54-3.88-1.54-.52-1.33-1.28-1.68-1.28-1.68-1.05-.72.08-.7.08-.7 1.16.08 1.77 1.19 1.77 1.19 1.03 1.76 2.7 1.25 3.36.96.1-.75.4-1.25.73-1.54-2.55-.29-5.24-1.28-5.24-5.69 0-1.26.45-2.28 1.19-3.09-.12-.29-.52-1.46.11-3.05 0 0 .97-.31 3.18 1.18a11.06 11.06 0 0 1 5.8 0c2.21-1.49 3.18-1.18 3.18-1.18.63 1.59.23 2.76.11 3.05.74.81 1.19 1.83 1.19 3.09 0 4.42-2.69 5.39-5.26 5.68.41.36.78 1.06.78 2.14 0 1.54-.01 2.79-.01 3.17 0 .31.21.67.8.56A11.51 11.51 0 0 0 23.5 12C23.5 5.65 18.35.5 12 .5z"/></svg>
  {{else if eq .Type "facebook"}}
    <svg width="20" height="20" viewBox="0 0 24 24" fill="#1877F2"><path d="M24 12.073C24 5.405 18.627 0 12 0S0 5.405 0 12.073C0 18.1 4.388 23.094 10.125 24v-8.437H7.078v-3.49h3.047V9.41c0-3.025 1.792-4.697 4.533-4.697 1.312 0 2.686.236 2.686.236v2.971H15.83c-1.491 0-1.956.93-1.956 1.886v2.267h3.328l-.532 3.49h-2.796V24C19.612 23.094 24 18.1 24 12.073z"/></svg>
  {{else if eq .Type "local"}}
    <svg width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="#555555" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="4" width="20" height="16" rx="2"/><path d="m22 7-8.97 5.7a1.94 1.94 0 0 1-2.06 0L2 7"/></svg>
  {{else}}
    <svg width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="#3399ff" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><path d="M2 12h20"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/></svg>
  {{end}}
{{end}}

{{define "login_chooser"}}
{{template "base_start" .}}
  <h2 class="theme-heading">Log in to {{.IssuerName}}</h2>
  <p class="theme-subtitle">Select an identity provider to sign in.</p>
  {{range .Connectors}}
    <a class="dex-btn" href="/auth/{{.ID}}?req={{$.ReqID}}">
      <span class="dex-btn-icon">{{template "connector_icon" .}}</span>
      <span class="dex-btn-text">Log in with {{.Name}}</span>
    </a>
  {{end}}
{{template "base_end"}}
{{end}}

{{define "password_login"}}
{{template "base_start" .}}
  <h2 class="theme-heading">Log in to Your Account</h2>
  <p class="theme-subtitle">Sign in via <strong>{{.ConnectorName}}</strong></p>
  {{if .Invalid}}
    <div class="dex-error-box">Invalid Email Address and password.</div>
  {{end}}
  <form method="post" action="/auth/{{.ConnectorID}}?req={{.ReqID}}">
    <div class="theme-form-row">
      <label class="theme-form-label" for="login">Email Address</label>
      <input class="theme-form-input" id="login" name="login" type="text" autocomplete="username" placeholder="email address" value="{{.Username}}" required autofocus>
    </div>
    <div class="theme-form-row">
      <label class="theme-form-label" for="password">Password</label>
      <input class="theme-form-input" id="password" name="password" type="password" autocomplete="current-password" placeholder="password" required>
    </div>
    <button class="dex-btn dex-btn--primary" type="submit" style="margin-top:18px">Login</button>
  </form>
{{template "base_end"}}
{{end}}

{{define "approval"}}
{{template "base_start" .}}
  <h2 class="theme-heading">Grant Access</h2>
  <p class="theme-subtitle"><strong>{{.ClientName}}</strong> would like to access your account (<code>{{.Username}}</code>):</p>
  <ul class="dex-list">
    {{range .Scopes}}
      <li>
        <span class="dex-check">&#10003;</span>
        <span>
          {{if eq . "openid"}}Verify your identity (<code>openid</code>)
          {{else if eq . "email"}}View your email address (<code>email</code>)
          {{else if eq . "profile"}}View your basic profile info (<code>profile</code>)
          {{else if eq . "groups"}}View your group memberships (<code>groups</code>)
          {{else if eq . "offline_access"}}Have offline access / refresh tokens (<code>offline_access</code>)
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
  <h2 class="theme-heading">Login Successful</h2>
  <p class="theme-subtitle">Please copy this code, switch to your application and paste it there:</p>
  <code class="dex-oob-code">{{.Code}}</code>
{{template "base_end"}}
{{end}}

{{define "device_verify"}}
{{template "base_start" .}}
  <h2 class="theme-heading">Authorize Device</h2>
  <p class="theme-subtitle">Enter the user code displayed on your device to sign in to {{.IssuerName}}.</p>
  {{if .Invalid}}
    <div class="dex-error-box">Invalid or expired user code. Please try again.</div>
  {{end}}
  <form method="post" action="/device">
    <div class="theme-form-row">
      <label class="theme-form-label" for="user_code">User Code</label>
      <input class="theme-form-input" id="user_code" name="user_code" type="text" placeholder="ABCD-EFGH" value="{{.UserCode}}" style="text-transform:uppercase;letter-spacing:0.12em;text-align:center;font-family:ui-monospace,monospace;font-size:16px" required autofocus>
    </div>
    <button class="dex-btn dex-btn--primary" type="submit" style="margin-top:16px">Submit</button>
  </form>
{{template "base_end"}}
{{end}}

{{define "device_success"}}
{{template "base_start" .}}
  <div class="dex-success-icon">&#10003;</div>
  <h2 class="theme-heading">Login Successful</h2>
  <p class="theme-subtitle">Your device has been authorized. You may close this window and return to your device.</p>
{{template "base_end"}}
{{end}}

{{define "error"}}
{{template "base_start" .}}
  <h2 class="theme-heading">Authentication Error</h2>
  <div class="dex-error-box"><strong>{{.Code}}</strong>: {{.Description}}</div>
  <a class="dex-btn dex-btn--cancel" href="/console">Back to Console</a>
{{template "base_end"}}
{{end}}
`))
