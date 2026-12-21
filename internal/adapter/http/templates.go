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
    body { font-family: system-ui, -apple-system, sans-serif; background: #f4f6f9; color: #1f2937; display: flex; align-items: center; justify-content: center; min-height: 100vh; margin: 0; }
    .card { background: #fff; padding: 2rem; border-radius: 12px; box-shadow: 0 8px 24px rgba(0,0,0,.08); width: 100%; max-width: 400px; }
    h1 { font-size: 1.25rem; margin: 0 0 .5rem; }
    p.sub { color: #6b7280; font-size: .9rem; margin: 0 0 1.25rem; }
    .btn { display: block; width: 100%; box-sizing: border-box; text-align: center; padding: .7rem 1rem; border-radius: 8px; border: 1px solid #d1d5db; background: #2563eb; color: #fff; font-weight: 600; text-decoration: none; cursor: pointer; margin-bottom: .75rem; font-size: .95rem; }
    .btn.secondary { background: #fff; color: #374151; }
    label { display: block; font-size: .85rem; font-weight: 600; margin-bottom: .3rem; }
    input[type=text], input[type=password] { width: 100%; box-sizing: border-box; padding: .65rem .75rem; border: 1px solid #d1d5db; border-radius: 8px; margin-bottom: 1rem; font-size: .95rem; }
    .err { background: #fef2f2; color: #b91c1c; border: 1px solid #fecaca; padding: .75rem; border-radius: 8px; margin-bottom: 1rem; font-size: .9rem; }
    ul.scopes { padding-left: 1.2rem; margin: .5rem 0 1.5rem; color: #374151; }
    code.oob { display: block; padding: .75rem; background: #f3f4f6; border-radius: 8px; word-break: break-all; font-size: .9rem; }
  </style>
</head>
<body><div class="card">{{end}}

{{define "base_end"}}</div></body></html>{{end}}

{{define "login_chooser"}}
{{template "base_start" .}}
  <h1>Log in to {{.IssuerName}}</h1>
  <p class="sub">Choose an identity provider to continue.</p>
  {{range .Connectors}}
    <a class="btn" href="/auth/{{.ID}}?req={{$.ReqID}}">Log in with {{.Name}}</a>
  {{end}}
{{template "base_end"}}
{{end}}

{{define "password_login"}}
{{template "base_start" .}}
  <h1>Log in with {{.ConnectorName}}</h1>
  <p class="sub">{{.IssuerName}}</p>
  {{if .Invalid}}
    <div class="err">Invalid email address or password.</div>
  {{end}}
  <form method="post" action="/auth/{{.ConnectorID}}?req={{.ReqID}}">
    <label for="login">Email</label>
    <input id="login" name="login" type="text" autocomplete="username" value="{{.Username}}" required>
    <label for="password">Password</label>
    <input id="password" name="password" type="password" autocomplete="current-password" required>
    <button class="btn" type="submit">Sign In</button>
  </form>
{{template "base_end"}}
{{end}}

{{define "approval"}}
{{template "base_start" .}}
  <h1>Grant Access</h1>
  <p class="sub"><strong>{{.ClientName}}</strong> is requesting access to your account ({{.Username}}):</p>
  <ul class="scopes">
    {{range .Scopes}}<li>{{.}}</li>{{end}}
  </ul>
  <form method="post" action="/approval">
    <input type="hidden" name="req" value="{{.ReqID}}">
    <button class="btn" type="submit" name="approval" value="approve">Grant Access</button>
    <button class="btn secondary" type="submit" name="approval" value="rejected">Cancel</button>
  </form>
{{template "base_end"}}
{{end}}

{{define "oob"}}
{{template "base_start" .}}
  <h1>Authorization Code</h1>
  <p class="sub">Copy this code and paste it into your CLI application:</p>
  <code class="oob">{{.Code}}</code>
{{template "base_end"}}
{{end}}

{{define "device_verify"}}
{{template "base_start" .}}
  <h1>Authorize Device</h1>
  <p class="sub">Enter the code displayed on your device to sign in to {{.IssuerName}}.</p>
  {{if .Invalid}}
    <div class="err">Invalid or expired user code. Please try again.</div>
  {{end}}
  <form method="post" action="/device">
    <label for="user_code">Device Code</label>
    <input id="user_code" name="user_code" type="text" placeholder="ABCD-EFGH" value="{{.UserCode}}" required>
    <button class="btn" type="submit">Continue</button>
  </form>
{{template "base_end"}}
{{end}}

{{define "device_success"}}
{{template "base_start" .}}
  <h1>Device Authorized</h1>
  <p class="sub">You have signed in successfully. You may now close this browser window and return to your device.</p>
{{template "base_end"}}
{{end}}

{{define "error"}}
{{template "base_start" .}}
  <h1>Authentication Error</h1>
  <div class="err"><strong>{{.Code}}</strong>: {{.Description}}</div>
{{template "base_end"}}
{{end}}
`))
