package console

import "html/template"

var consoleTmpl = template.Must(template.New("console").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{{.IssuerName}} — Developer Console</title>
  <style>
    :root { --bg:#0b1020; --card:#131b31; --border:#233052; --text:#e5e7eb; --muted:#94a3b8; --accent:#3b82f6; --accent2:#10b981; --danger:#ef4444; }
    * { box-sizing: border-box; }
    body { margin:0; font-family: system-ui, -apple-system, Segoe UI, sans-serif; background:var(--bg); color:var(--text); }
    header { display:flex; align-items:center; justify-content:space-between; padding:1rem 1.5rem; background:var(--card); border-bottom:1px solid var(--border); }
    header h1 { margin:0; font-size:1.1rem; display:flex; align-items:center; gap:.5rem; }
    .badge { font-size:.72rem; background:#1e293b; color:#93c5fd; padding:.2rem .55rem; border-radius:999px; border:1px solid #334155; }
    main { max-width:1080px; margin:1.5rem auto; padding:0 1rem 3rem; }
    .tabs { display:flex; gap:.5rem; margin-bottom:1.25rem; flex-wrap:wrap; }
    .tab { padding:.55rem 1rem; border-radius:8px; border:1px solid var(--border); background:var(--card); color:var(--muted); cursor:pointer; font-weight:600; font-size:.9rem; }
    .tab.active { background:var(--accent); color:#fff; border-color:var(--accent); }
    .panel { display:none; }
    .panel.active { display:block; }
    .card { background:var(--card); border:1px solid var(--border); border-radius:12px; padding:1.25rem; margin-bottom:1.25rem; }
    .card h2 { margin:0 0 .75rem; font-size:1rem; }
    .grid { display:grid; grid-template-columns: repeat(auto-fit, minmax(280px, 1fr)); gap:1rem; }
    label { display:block; font-size:.82rem; color:var(--muted); margin:.6rem 0 .25rem; }
    input, textarea, select { width:100%; padding:.6rem .75rem; border-radius:8px; border:1px solid var(--border); background:#0d1426; color:var(--text); font-size:.9rem; }
    textarea { min-height:74px; font-family:ui-monospace, monospace; }
    .row { display:flex; gap:.5rem; align-items:center; flex-wrap:wrap; }
    .btn { padding:.55rem .95rem; border-radius:8px; border:1px solid var(--accent); background:var(--accent); color:#fff; font-weight:600; cursor:pointer; font-size:.88rem; }
    .btn.secondary { background:#1e293b; border-color:#334155; color:var(--text); }
    .btn.green { background:var(--accent2); border-color:var(--accent2); color:#042f2e; }
    .btn.danger { background:var(--danger); border-color:var(--danger); color:#fff; }
    .btn.sm { padding:.35rem .65rem; font-size:.78rem; }
    table { width:100%; border-collapse:collapse; font-size:.86rem; }
    th, td { text-align:left; padding:.6rem .5rem; border-bottom:1px solid var(--border); vertical-align:top; }
    th { color:var(--muted); font-weight:600; }
    code, pre { font-family:ui-monospace, Consolas, monospace; font-size:.82rem; }
    pre { background:#090e1c; border:1px solid var(--border); border-radius:8px; padding:.85rem; overflow:auto; max-height:320px; color:#cbd5e1; margin:.5rem 0 0; }
    .ep { display:flex; justify-content:space-between; align-items:center; gap:.5rem; padding:.5rem .7rem; background:#0d1426; border:1px solid var(--border); border-radius:8px; margin-bottom:.5rem; }
    .ep span { font-size:.8rem; color:var(--muted); min-width:120px; }
    .ep code { flex:1; overflow:hidden; text-overflow:ellipsis; white-space:nowrap; color:#93c5fd; }
    .msg { padding:.65rem .85rem; border-radius:8px; margin-bottom:1rem; font-size:.88rem; display:none; }
    .msg.ok { display:block; background:#064e3b; border:1px solid #10b981; color:#d1fae5; }
    .msg.err { display:block; background:#450a0a; border:1px solid #ef4444; color:#fecaca; }
    .auth-gate { max-width:420px; margin:4rem auto; }
  </style>
</head>
<body>
<header>
  <h1>{{.IssuerName}} <span class="badge">Developer Console</span></h1>
  <div class="row">
    <span id="authStatus" class="badge">Locked</span>
    <button id="lockBtn" class="btn secondary sm" style="display:none" onclick="lockConsole()">Lock</button>
  </div>
</header>

<main>
  <div id="toast" class="msg"></div>

  <!-- Admin Token Unlock Gate -->
  <div id="gate" class="card auth-gate">
    <h2>Unlock Developer Console</h2>
    <p style="color:var(--muted);font-size:.88rem;margin-top:0">Enter your <code>ADMIN_TOKEN</code> (default dev: <code>dev-admin-token</code>) to manage OAuth2 clients, users, and sessions, or jump straight to the OIDC Playground.</p>
    <label for="tokenInput">Admin Bearer Token</label>
    <input id="tokenInput" type="password" placeholder="dev-admin-token">
    <div class="row" style="margin-top:1rem">
      <button class="btn" onclick="unlockConsole()">Unlock Admin Console</button>
      <button class="btn secondary" onclick="openPlaygroundOnly()">Open Playground Only</button>
    </div>
  </div>

  <!-- Main Console Workspace -->
  <div id="workspace" style="display:none">
    <div class="tabs">
      <button class="tab active" data-tab="overview" onclick="switchTab('overview')">Overview &amp; Endpoints</button>
      <button class="tab" data-tab="clients" onclick="switchTab('clients')">OAuth2 Clients</button>
      <button class="tab" data-tab="connectors" onclick="switchTab('connectors')">Connectors (IdPs)</button>
      <button class="tab" data-tab="users" onclick="switchTab('users')">Users &amp; Sessions</button>
      <button class="tab" data-tab="playground" onclick="switchTab('playground')">OIDC Playground</button>
    </div>

    <!-- TAB 1: Overview -->
    <section id="tab-overview" class="panel active">
      <div class="card">
        <h2>OIDC / OAuth 2.0 Integration Endpoints</h2>
        <p style="color:var(--muted);font-size:.86rem;margin-top:0">Copy these URLs into any OIDC client library (NextAuth, Auth.js, Spring Security, Keycloak, Kubernetes, Go, Python...).</p>
        <div id="endpointList"></div>
      </div>
    </section>

    <!-- TAB 2: Clients -->
    <section id="tab-clients" class="panel">
      <div class="grid">
        <div class="card">
          <h2>Register New OAuth2 Client</h2>
          <label>Client Name</label>
          <input id="cName" placeholder="My Next.js App">
          <label>Client ID (optional — auto-generated if empty)</label>
          <input id="cID" placeholder="my-nextjs-app">
          <label>Redirect URIs (one per line)</label>
          <textarea id="cRedirects" placeholder="https://myapp.com/api/auth/callback&#10;http://localhost:3000/callback"></textarea>
          <label class="row" style="margin-top:.75rem;cursor:pointer">
            <input id="cPublic" type="checkbox" style="width:auto"> Public Client (SPA / Mobile / CLI — uses PKCE, no secret)
          </label>
          <div style="margin-top:1rem">
            <button class="btn" onclick="createClient()">Create Client</button>
          </div>
          <pre id="createdClientOut" style="display:none"></pre>
        </div>

        <div class="card">
          <div class="row" style="justify-content:space-between">
            <h2 style="margin:0">Registered Clients</h2>
            <button class="btn secondary sm" onclick="loadClients()">Refresh</button>
          </div>
          <div style="overflow:auto;margin-top:.75rem">
            <table>
              <thead><tr><th>ID / Name</th><th>Type</th><th>Redirect URIs</th><th></th></tr></thead>
              <tbody id="clientsTable"></tbody>
            </table>
          </div>
        </div>
      </div>
    </section>

    <!-- TAB 2B: Connectors (Google / GitHub / Facebook / OIDC) -->
    <section id="tab-connectors" class="panel">
      <div class="grid">
        <div class="card">
          <h2>Add Upstream Identity Provider</h2>
          <p style="color:var(--muted);font-size:.82rem;margin-top:0">Hot-reloads immediately &amp; persists in PostgreSQL (when <code>DATABASE_URL</code> is set). Copy Callback URL into your provider console:</p>
          <div class="ep" style="margin-bottom:.75rem"><span>Callback URL</span><code id="connCallbackHint"></code><button class="btn secondary sm" onclick="copyText(ISSUER + '/callback')">Copy</button></div>
          <label>Provider Type</label>
          <select id="connType" onchange="onConnTypeChange()">
            <option value="google">Google (OIDC Auto-Discovery)</option>
            <option value="github">GitHub (OAuth2 + Private Email / Orgs)</option>
            <option value="facebook">Facebook (Graph API v19.0)</option>
            <option value="oidc">Generic OIDC (Keycloak / Auth0 / Entra ID / Okta)</option>
          </select>
          <label>Connector ID</label>
          <input id="connID" placeholder="google">
          <label>Display Name</label>
          <input id="connName" placeholder="Google">
          <div id="connIssuerWrap" style="display:none">
            <label>OIDC Issuer URL</label>
            <input id="connIssuer" placeholder="https://keycloak.example.com/realms/master">
          </div>
          <label>Client ID</label>
          <input id="connClientID" placeholder="paste provider client_id">
          <label>Client Secret</label>
          <input id="connClientSecret" type="password" placeholder="paste provider client_secret">
          <div id="connOrgsWrap" style="display:none">
            <label class="row" style="margin-top:.75rem;cursor:pointer">
              <input id="connLoadOrgs" type="checkbox" style="width:auto"> Load GitHub Organizations into <code>groups</code> claim
            </label>
          </div>
          <div style="margin-top:1rem">
            <button class="btn" onclick="createConnector()">Save &amp; Activate Connector</button>
          </div>
        </div>

        <div class="card">
          <div class="row" style="justify-content:space-between">
            <h2 style="margin:0">Active Connectors</h2>
            <button class="btn secondary sm" onclick="loadConnectors()">Refresh</button>
          </div>
          <div style="overflow:auto;margin-top:.75rem">
            <table>
              <thead><tr><th>ID / Name</th><th>Type</th><th>Source</th><th></th></tr></thead>
              <tbody id="connectorsTable"></tbody>
            </table>
          </div>
        </div>
      </div>
    </section>

    <!-- TAB 3: Users & Sessions -->
    <section id="tab-users" class="panel">
      <div class="grid">
        <div class="card">
          <h2>Create Local User</h2>
          <label>Email</label>
          <input id="uEmail" placeholder="dev@company.com">
          <label>Username</label>
          <input id="uName" placeholder="Dev User">
          <label>Password</label>
          <input id="uPass" type="password" placeholder="StrongPassword123!">
          <div style="margin-top:1rem"><button class="btn" onclick="createUser()">Create User</button></div>
        </div>

        <div class="card">
          <h2>Manual JWT Blacklist (Redis)</h2>
          <label>JWT ID (<code>jti</code>)</label>
          <input id="blJti" placeholder="paste jti from decoded token">
          <label>TTL (seconds)</label>
          <input id="blTTL" type="number" value="3600">
          <div style="margin-top:1rem"><button class="btn danger" onclick="blacklistJTI()">Blacklist JWT</button></div>
        </div>
      </div>

      <div class="card">
        <div class="row" style="justify-content:space-between">
          <h2 style="margin:0">Local Users</h2>
          <button class="btn secondary sm" onclick="loadUsers()">Refresh</button>
        </div>
        <div style="overflow:auto;margin-top:.75rem">
          <table>
            <thead><tr><th>Email</th><th>Username</th><th>User ID</th><th>Actions</th></tr></thead>
            <tbody id="usersTable"></tbody>
          </table>
        </div>
      </div>

      <div class="card">
        <div class="row" style="justify-content:space-between">
          <h2 style="margin:0">Active Refresh Token Sessions</h2>
          <button class="btn secondary sm" onclick="loadSessions()">Refresh</button>
        </div>
        <div style="overflow:auto;margin-top:.75rem">
          <table>
            <thead><tr><th>Token ID</th><th>Client</th><th>User / Email</th><th>Connector</th><th></th></tr></thead>
            <tbody id="sessionsTable"></tbody>
          </table>
        </div>
      </div>
    </section>

    <!-- TAB 4: OIDC Playground -->
    <section id="tab-playground" class="panel">
      <div class="card">
        <h2>Interactive OIDC + PKCE (S256) Playground</h2>
        <p style="color:var(--muted);font-size:.86rem;margin-top:0">Test the full end-user login flow right in your browser using the built-in public PKCE client <code>dex-playground</code>.</p>
        <div class="row">
          <input id="pgScopes" value="openid email profile groups offline_access" style="max-width:420px">
          <button class="btn green" onclick="startPlaygroundLogin()">1-Click Test Login (PKCE S256)</button>
        </div>
      </div>

      <div id="pgResultCard" class="card" style="display:none">
        <h2>Live Tokens &amp; Actions</h2>
        <div class="row" style="margin-bottom:.75rem">
          <button class="btn secondary sm" onclick="pgCallUserInfo()">GET /userinfo</button>
          <button class="btn secondary sm" onclick="pgCallIntrospect()">POST /introspect</button>
          <button class="btn secondary sm" onclick="pgRefresh()">Refresh Token</button>
          <button class="btn danger sm" onclick="pgRevokeAccess()">POST /revoke (Access JWT)</button>
          <button class="btn danger sm" onclick="pgLogoutAll()">POST /logout (All Devices)</button>
        </div>
        <label>Decoded ID Token Claims</label>
        <pre id="pgDecodedID"></pre>
        <label>Action Response / Raw Token Output</label>
        <pre id="pgActionOut"></pre>
      </div>
    </section>
  </div>
</main>

<script>
const ISSUER = {{.IssuerURL}} || window.location.origin;
let adminToken = sessionStorage.getItem("dex_admin_token") || "";
let pgTokens = JSON.parse(sessionStorage.getItem("dex_pg_tokens") || "null");

function toast(msg, isErr) {
  const el = document.getElementById("toast");
  el.textContent = msg;
  el.className = "msg " + (isErr ? "err" : "ok");
  setTimeout(() => { el.className = "msg"; }, 4500);
}

async function api(path, opts = {}) {
  const headers = Object.assign({ "Content-Type": "application/json" }, opts.headers || {});
  if (adminToken) headers["Authorization"] = "Bearer " + adminToken;
  const res = await fetch("/console/api" + path, Object.assign({}, opts, { headers }));
  if (res.status === 204) return null;
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || ("HTTP " + res.status));
  return data;
}

async function unlockConsole() {
  adminToken = document.getElementById("tokenInput").value.trim();
  try {
    await api("/version");
    sessionStorage.setItem("dex_admin_token", adminToken);
    enterWorkspace(true);
    toast("Console unlocked", false);
  } catch (e) {
    adminToken = "";
    toast("Invalid admin token: " + e.message, true);
  }
}

function openPlaygroundOnly() {
  enterWorkspace(false);
  switchTab("playground");
}

function lockConsole() {
  adminToken = "";
  sessionStorage.removeItem("dex_admin_token");
  document.getElementById("workspace").style.display = "none";
  document.getElementById("gate").style.display = "block";
  document.getElementById("authStatus").textContent = "Locked";
  document.getElementById("lockBtn").style.display = "none";
}

function enterWorkspace(unlocked) {
  document.getElementById("gate").style.display = "none";
  document.getElementById("workspace").style.display = "block";
  document.getElementById("authStatus").textContent = unlocked ? "Admin Unlocked" : "Playground Mode";
  document.getElementById("lockBtn").style.display = "inline-block";
  renderEndpoints();
  if (unlocked) {
    loadClients();
    loadConnectors();
    loadUsers();
    loadSessions();
  }
  const cbHint = document.getElementById("connCallbackHint");
  if (cbHint) cbHint.textContent = ISSUER + "/callback";
  onConnTypeChange();
}

function switchTab(name) {
  document.querySelectorAll(".tab").forEach(t => t.classList.toggle("active", t.dataset.tab === name));
  document.querySelectorAll(".panel").forEach(p => p.classList.toggle("active", p.id === "tab-" + name));
}

function renderEndpoints() {
  const eps = [
    ["Issuer", ISSUER],
    ["Discovery", ISSUER + "/.well-known/openid-configuration"],
    ["Authorization", ISSUER + "/auth"],
    ["Token", ISSUER + "/token"],
    ["JWKS", ISSUER + "/keys"],
    ["UserInfo", ISSUER + "/userinfo"],
    ["Revocation", ISSUER + "/revoke"],
    ["Introspection", ISSUER + "/introspect"],
    ["Device Auth", ISSUER + "/device/code"],
    ["Logout", ISSUER + "/logout"]
  ];
  document.getElementById("endpointList").innerHTML = eps.map(([k, v]) =>
    '<div class="ep"><span>' + k + '</span><code>' + v + '</code><button class="btn secondary sm" onclick="copyText(\'' + v + '\')">Copy</button></div>'
  ).join("");
}

function copyText(txt) {
  navigator.clipboard.writeText(txt).then(() => toast("Copied: " + txt, false));
}

async function loadClients() {
  try {
    const data = await api("/clients");
    const rows = (data.clients || []).map(c =>
      '<tr><td><strong>' + esc(c.id) + '</strong><br><span style="color:var(--muted)">' + esc(c.name) + '</span></td>' +
      '<td>' + (c.public ? '<span class="badge">Public/PKCE</span>' : '<span class="badge">Confidential</span>') + '</td>' +
      '<td><code>' + esc((c.redirect_uris || []).join("\n")) + '</code></td>' +
      '<td><button class="btn danger sm" onclick="deleteClient(\'' + esc(c.id) + '\')">Delete</button></td></tr>'
    ).join("");
    document.getElementById("clientsTable").innerHTML = rows || '<tr><td colspan="4" style="color:var(--muted)">No clients</td></tr>';
  } catch (e) { toast(e.message, true); }
}

async function createClient() {
  const uris = document.getElementById("cRedirects").value.split(/\r?\n/).map(s => s.trim()).filter(Boolean);
  try {
    const created = await api("/clients", {
      method: "POST",
      body: JSON.stringify({
        id: document.getElementById("cID").value.trim(),
        name: document.getElementById("cName").value.trim(),
        public: document.getElementById("cPublic").checked,
        redirect_uris: uris
      })
    });
    const out = document.getElementById("createdClientOut");
    out.style.display = "block";
    out.textContent = JSON.stringify(created, null, 2);
    toast("Client created: " + created.id, false);
    loadClients();
  } catch (e) { toast(e.message, true); }
}

async function deleteClient(id) {
  try {
    await api("/clients/" + encodeURIComponent(id), { method: "DELETE" });
    toast("Deleted client " + id, false);
    loadClients();
  } catch (e) { toast(e.message, true); }
}

function onConnTypeChange() {
  const t = document.getElementById("connType").value;
  document.getElementById("connIssuerWrap").style.display = t === "oidc" ? "block" : "none";
  document.getElementById("connOrgsWrap").style.display = t === "github" ? "block" : "none";
  const defaults = { google: ["google", "Google"], github: ["github", "GitHub"], facebook: ["facebook", "Facebook"], oidc: ["corp-oidc", "Corporate SSO"] };
  const [defID, defName] = defaults[t] || [t, t];
  document.getElementById("connID").placeholder = defID;
  document.getElementById("connName").placeholder = defName;
}

async function loadConnectors() {
  try {
    const data = await api("/connectors");
    const rows = (data.connectors || []).map(c =>
      '<tr><td><strong>' + esc(c.id) + '</strong><br><span style="color:var(--muted)">' + esc(c.name) + '</span></td>' +
      '<td><span class="badge">' + esc(c.type) + '</span></td>' +
      '<td>' + (c.persistent ? '<span class="badge" style="color:#6ee7b7">Saved in DB</span>' : '<span class="badge">Static</span>') + '</td>' +
      '<td>' + (c.persistent ? '<button class="btn danger sm" onclick="deleteConnector(\'' + esc(c.id) + '\')">Delete</button>' : '') + '</td></tr>'
    ).join("");
    document.getElementById("connectorsTable").innerHTML = rows || '<tr><td colspan="4" style="color:var(--muted)">No connectors</td></tr>';
  } catch (e) { toast(e.message, true); }
}

async function createConnector() {
  const type = document.getElementById("connType").value;
  const id = document.getElementById("connID").value.trim() || type;
  const name = document.getElementById("connName").value.trim() || document.getElementById("connName").placeholder;
  const cfg = {
    client_id: document.getElementById("connClientID").value.trim(),
    client_secret: document.getElementById("connClientSecret").value.trim(),
    redirect_uri: ISSUER + "/callback"
  };
  if (type === "oidc") cfg.issuer = document.getElementById("connIssuer").value.trim();
  if (type === "github") cfg.load_orgs = document.getElementById("connLoadOrgs").checked;
  try {
    const created = await api("/connectors", {
      method: "POST",
      body: JSON.stringify({ type, id, name, config: cfg })
    });
    toast("Connector activated & saved: " + created.id, false);
    document.getElementById("connClientID").value = "";
    document.getElementById("connClientSecret").value = "";
    loadConnectors();
  } catch (e) { toast(e.message, true); }
}

async function deleteConnector(id) {
  try {
    await api("/connectors/" + encodeURIComponent(id), { method: "DELETE" });
    toast("Deleted connector " + id, false);
    loadConnectors();
  } catch (e) { toast(e.message, true); }
}

async function loadUsers() {
  try {
    const data = await api("/passwords");
    const rows = (data.passwords || []).map(u =>
      '<tr><td>' + esc(u.email) + '</td><td>' + esc(u.username) + '</td><td><code>' + esc(u.user_id) + '</code></td>' +
      '<td class="row"><button class="btn danger sm" onclick="revokeAllUser(\'' + esc(u.user_id) + '\')">Global Logout</button>' +
      '<button class="btn secondary sm" onclick="deleteUser(\'' + esc(u.email) + '\')">Delete</button></td></tr>'
    ).join("");
    document.getElementById("usersTable").innerHTML = rows || '<tr><td colspan="4" style="color:var(--muted)">No local users</td></tr>';
  } catch (e) { toast(e.message, true); }
}

async function createUser() {
  try {
    await api("/passwords", {
      method: "POST",
      body: JSON.stringify({
        email: document.getElementById("uEmail").value.trim(),
        username: document.getElementById("uName").value.trim(),
        password: document.getElementById("uPass").value
      })
    });
    toast("User created", false);
    loadUsers();
  } catch (e) { toast(e.message, true); }
}

async function deleteUser(email) {
  try {
    await api("/passwords/" + encodeURIComponent(email), { method: "DELETE" });
    toast("Deleted user " + email, false);
    loadUsers();
  } catch (e) { toast(e.message, true); }
}

async function loadSessions() {
  try {
    const data = await api("/refresh-tokens");
    const rows = (data.refresh_tokens || []).map(s =>
      '<tr><td><code>' + esc(s.id) + '</code></td><td>' + esc(s.client_id) + '</td><td>' + esc(s.email || s.user_id) + '</td><td>' + esc(s.connector_id) + '</td>' +
      '<td><button class="btn danger sm" onclick="revokeSession(\'' + esc(s.id) + '\')">Revoke</button></td></tr>'
    ).join("");
    document.getElementById("sessionsTable").innerHTML = rows || '<tr><td colspan="5" style="color:var(--muted)">No active refresh tokens</td></tr>';
  } catch (e) { toast(e.message, true); }
}

async function revokeSession(id) {
  try {
    await api("/refresh-tokens/" + encodeURIComponent(id), { method: "DELETE" });
    toast("Revoked refresh token " + id, false);
    loadSessions();
  } catch (e) { toast(e.message, true); }
}

async function revokeAllUser(uid) {
  try {
    const res = await api("/users/" + encodeURIComponent(uid) + "/revoke-all", { method: "POST" });
    toast("Global logout complete (" + res.revoked_refresh_tokens + " refresh tokens revoked)", false);
    loadSessions();
  } catch (e) { toast(e.message, true); }
}

async function blacklistJTI() {
  try {
    await api("/tokens/blacklist", {
      method: "POST",
      body: JSON.stringify({
        jti: document.getElementById("blJti").value.trim(),
        ttl_seconds: parseInt(document.getElementById("blTTL").value || "3600", 10)
      })
    });
    toast("JWT blacklisted in revocation store", false);
  } catch (e) { toast(e.message, true); }
}

// --- OIDC PKCE Playground ---

function b64url(bytes) {
  return btoa(String.fromCharCode(...new Uint8Array(bytes))).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

async function startPlaygroundLogin() {
  const rand = crypto.getRandomValues(new Uint8Array(32));
  const verifier = b64url(rand);
  const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(verifier));
  const challenge = b64url(digest);
  const state = b64url(crypto.getRandomValues(new Uint8Array(12)));
  sessionStorage.setItem("dex_pg_verifier", verifier);
  sessionStorage.setItem("dex_pg_state", state);

  const scopes = document.getElementById("pgScopes").value.trim() || "openid email profile";
  const params = new URLSearchParams({
    client_id: "dex-playground",
    redirect_uri: window.location.origin + "/console/callback",
    response_type: "code",
    scope: scopes,
    state: state,
    nonce: b64url(crypto.getRandomValues(new Uint8Array(12))),
    code_challenge: challenge,
    code_challenge_method: "S256"
  });
  window.location.href = "/auth?" + params.toString();
}

function decodeJWT(jwt) {
  try {
    const parts = jwt.split(".");
    return JSON.parse(atob(parts[1].replace(/-/g, "+").replace(/_/g, "/")));
  } catch { return { error: "unable to decode jwt" }; }
}

function showPlaygroundTokens(tok, extraOut) {
  pgTokens = tok;
  sessionStorage.setItem("dex_pg_tokens", JSON.stringify(tok));
  document.getElementById("pgResultCard").style.display = "block";
  document.getElementById("pgDecodedID").textContent = JSON.stringify(decodeJWT(tok.id_token || tok.access_token || ""), null, 2);
  document.getElementById("pgActionOut").textContent = JSON.stringify(extraOut || tok, null, 2);
}

async function handlePendingPlaygroundCallback() {
  const raw = sessionStorage.getItem("dex_pg_callback");
  if (!raw) return;
  sessionStorage.removeItem("dex_pg_callback");
  const cb = JSON.parse(raw);
  if (cb.error) {
    toast("OIDC error: " + cb.error + " " + (cb.error_description || ""), true);
    return;
  }
  const verifier = sessionStorage.getItem("dex_pg_verifier") || "";
  const body = new URLSearchParams({
    grant_type: "authorization_code",
    client_id: "dex-playground",
    code: cb.code,
    redirect_uri: window.location.origin + "/console/callback",
    code_verifier: verifier
  });
  const res = await fetch("/token", { method: "POST", body });
  const tok = await res.json();
  if (!res.ok) {
    toast("Token exchange failed: " + (tok.error_description || tok.error), true);
    return;
  }
  showPlaygroundTokens(tok);
  toast("OIDC PKCE login succeeded!", false);
}

async function pgCallUserInfo() {
  const res = await fetch("/userinfo", { headers: { Authorization: "Bearer " + pgTokens.access_token } });
  document.getElementById("pgActionOut").textContent = "HTTP " + res.status + "\n" + JSON.stringify(await res.json(), null, 2);
}

async function pgCallIntrospect() {
  const body = new URLSearchParams({ client_id: "dex-playground", token: pgTokens.access_token });
  const res = await fetch("/introspect", { method: "POST", body });
  document.getElementById("pgActionOut").textContent = "HTTP " + res.status + "\n" + JSON.stringify(await res.json(), null, 2);
}

async function pgRefresh() {
  if (!pgTokens.refresh_token) return toast("No refresh_token (include offline_access scope)", true);
  const body = new URLSearchParams({ grant_type: "refresh_token", client_id: "dex-playground", refresh_token: pgTokens.refresh_token });
  const res = await fetch("/token", { method: "POST", body });
  const data = await res.json();
  if (res.ok) showPlaygroundTokens(data);
  else document.getElementById("pgActionOut").textContent = "HTTP " + res.status + "\n" + JSON.stringify(data, null, 2);
}

async function pgRevokeAccess() {
  const body = new URLSearchParams({ client_id: "dex-playground", token: pgTokens.access_token, token_type_hint: "access_token" });
  const res = await fetch("/revoke", { method: "POST", body });
  document.getElementById("pgActionOut").textContent = "POST /revoke -> HTTP " + res.status + " (Access JWT blacklisted! Try /userinfo or /introspect now.)";
}

async function pgLogoutAll() {
  const res = await fetch("/logout?all_devices=true", { method: "POST", headers: { Authorization: "Bearer " + pgTokens.access_token } });
  document.getElementById("pgActionOut").textContent = "HTTP " + res.status + "\n" + JSON.stringify(await res.json(), null, 2);
}

function esc(s) {
  return String(s || "").replace(/[&<>"']/g, c => ({ "&":"&amp;","<":"&lt;",">":"&gt;","\"":"&quot;","'":"&#39;" }[c]));
}

(async function init() {
  if (adminToken) {
    try { await api("/version"); enterWorkspace(true); } catch { adminToken = ""; }
  }
  if (window.location.hash === "#playground") {
    if (document.getElementById("workspace").style.display === "none") enterWorkspace(false);
    switchTab("playground");
  }
  if (pgTokens) showPlaygroundTokens(pgTokens);
  await handlePendingPlaygroundCallback();
})();
</script>
</body>
</html>`))
