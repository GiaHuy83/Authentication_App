package console

import "html/template"

var consoleTmpl = template.Must(template.New("console").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{{.IssuerName}} — Identity Console</title>
  <style>
    :root {
      --bg: #050811;
      --surface: rgba(13, 20, 36, 0.74);
      --surface-solid: #0d1424;
      --border: rgba(255, 255, 255, 0.08);
      --border-hi: rgba(129, 140, 248, 0.4);
      --text: #f1f5f9;
      --muted: #94a3b8;
      --accent: #6366f1;
      --accent-2: #06b6d4;
      --emerald: #10b981;
      --danger: #f43f5e;
    }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      min-height: 100vh;
      font-family: "Inter", system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
      background: var(--bg);
      color: var(--text);
      overflow-x: hidden;
      position: relative;
    }
    /* Cinematic aurora backdrop + subtle dot grid */
    body::before {
      content: "";
      position: fixed;
      inset: 0;
      background:
        radial-gradient(55% 45% at 15% 10%, rgba(99, 102, 241, 0.22), transparent 65%),
        radial-gradient(45% 45% at 88% 18%, rgba(6, 182, 212, 0.16), transparent 65%),
        radial-gradient(50% 50% at 50% 95%, rgba(139, 92, 246, 0.14), transparent 70%);
      pointer-events: none;
      z-index: 0;
    }
    body::after {
      content: "";
      position: fixed;
      inset: 0;
      background-image: radial-gradient(rgba(255, 255, 255, 0.05) 1px, transparent 1px);
      background-size: 28px 28px;
      mask-image: radial-gradient(ellipse at top, black 30%, transparent 80%);
      pointer-events: none;
      z-index: 0;
    }
    @keyframes fadeUp {
      from { opacity: 0; transform: translateY(12px); }
      to   { opacity: 1; transform: translateY(0); }
    }
    @keyframes pulseDot {
      0%, 100% { box-shadow: 0 0 0 0 rgba(16, 185, 129, 0.6); }
      50%      { box-shadow: 0 0 0 6px rgba(16, 185, 129, 0); }
    }

    /* Frosted Topbar */
    header {
      position: sticky;
      top: 0;
      z-index: 20;
      display: flex;
      align-items: center;
      justify-content: space-between;
      padding: 0.9rem 1.75rem;
      background: rgba(7, 11, 22, 0.72);
      backdrop-filter: blur(20px);
      -webkit-backdrop-filter: blur(20px);
      border-bottom: 1px solid var(--border);
    }
    .brand {
      display: flex;
      align-items: center;
      gap: 0.75rem;
    }
    .brand-icon {
      width: 36px;
      height: 36px;
      border-radius: 10px;
      background: linear-gradient(135deg, var(--accent), var(--accent-2));
      display: grid;
      place-items: center;
      box-shadow: 0 6px 20px rgba(99, 102, 241, 0.35);
    }
    header h1 {
      margin: 0;
      font-size: 1.05rem;
      font-weight: 700;
      letter-spacing: -0.01em;
      display: flex;
      align-items: center;
      gap: 0.6rem;
    }
    .pill {
      display: inline-flex;
      align-items: center;
      gap: 0.4rem;
      font-size: 0.74rem;
      font-weight: 600;
      padding: 0.28rem 0.68rem;
      border-radius: 999px;
      background: rgba(255, 255, 255, 0.05);
      border: 1px solid var(--border);
      color: #cbd5e1;
    }
    .pill.live {
      background: rgba(16, 185, 129, 0.12);
      border-color: rgba(16, 185, 129, 0.35);
      color: #6ee7b7;
    }
    .dot {
      width: 7px;
      height: 7px;
      border-radius: 50%;
      background: var(--emerald);
      animation: pulseDot 2s infinite;
    }

    main {
      position: relative;
      z-index: 1;
      max-width: 1140px;
      margin: 2rem auto;
      padding: 0 1.25rem 4rem;
    }

    /* Hero Banner */
    .hero {
      margin-bottom: 1.75rem;
      animation: fadeUp 0.4s ease both;
    }
    .hero h2 {
      margin: 0 0 0.35rem;
      font-size: 1.75rem;
      font-weight: 700;
      letter-spacing: -0.03em;
      background: linear-gradient(180deg, #ffffff 25%, #94a3b8 100%);
      -webkit-background-clip: text;
      -webkit-text-fill-color: transparent;
    }
    .hero p {
      margin: 0;
      font-size: 0.92rem;
      color: var(--muted);
    }

    /* Navigation Tabs */
    .tabs {
      display: inline-flex;
      gap: 0.35rem;
      padding: 0.35rem;
      margin-bottom: 1.5rem;
      border-radius: 14px;
      background: rgba(13, 20, 36, 0.8);
      border: 1px solid var(--border);
      backdrop-filter: blur(16px);
      flex-wrap: wrap;
    }
    .tab {
      padding: 0.55rem 1.05rem;
      border-radius: 10px;
      border: 1px solid transparent;
      background: transparent;
      color: var(--muted);
      cursor: pointer;
      font-weight: 600;
      font-size: 0.86rem;
      transition: all 0.18s ease;
    }
    .tab:hover { color: var(--text); background: rgba(255, 255, 255, 0.04); }
    .tab.active {
      background: linear-gradient(135deg, rgba(99, 102, 241, 0.9), rgba(79, 70, 229, 0.9));
      color: #ffffff;
      box-shadow: 0 6px 18px rgba(79, 70, 229, 0.35);
    }

    .panel { display: none; animation: fadeUp 0.35s cubic-bezier(0.16, 1, 0.3, 1) both; }
    .panel.active { display: block; }

    /* Glass Cards */
    .card {
      background: var(--surface);
      backdrop-filter: blur(22px);
      -webkit-backdrop-filter: blur(22px);
      border: 1px solid var(--border);
      border-radius: 18px;
      padding: 1.5rem;
      margin-bottom: 1.25rem;
      box-shadow: 0 18px 48px rgba(0, 0, 0, 0.35), inset 0 1px 0 rgba(255, 255, 255, 0.07);
    }
    .card h3 {
      margin: 0 0 0.85rem;
      font-size: 1.02rem;
      font-weight: 700;
      letter-spacing: -0.01em;
    }
    .grid {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(320px, 1fr));
      gap: 1.25rem;
    }
    .stats {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
      gap: 1rem;
      margin-bottom: 1.25rem;
    }
    .stat {
      background: var(--surface);
      border: 1px solid var(--border);
      border-radius: 16px;
      padding: 1.15rem 1.25rem;
      box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.06);
    }
    .stat-label { font-size: 0.76rem; color: var(--muted); text-transform: uppercase; letter-spacing: 0.06em; }
    .stat-val { font-size: 1.55rem; font-weight: 700; margin-top: 0.3rem; color: #ffffff; }

    /* Form Controls */
    label {
      display: block;
      font-size: 0.79rem;
      font-weight: 600;
      color: #cbd5e1;
      margin: 0.75rem 0 0.32rem;
    }
    input, textarea, select {
      width: 100%;
      padding: 0.68rem 0.85rem;
      border-radius: 11px;
      border: 1px solid var(--border);
      background: rgba(5, 8, 17, 0.72);
      color: var(--text);
      font-size: 0.9rem;
      outline: none;
      transition: border-color 0.2s, box-shadow 0.2s;
    }
    input:focus, textarea:focus, select:focus {
      border-color: var(--border-hi);
      box-shadow: 0 0 0 3px rgba(99, 102, 241, 0.18);
    }
    textarea { min-height: 78px; font-family: ui-monospace, Consolas, monospace; font-size: 0.84rem; }

    .row { display: flex; gap: 0.55rem; align-items: center; flex-wrap: wrap; }

    /* Buttons */
    .btn {
      padding: 0.62rem 1.05rem;
      border-radius: 10px;
      border: 1px solid rgba(255, 255, 255, 0.12);
      background: linear-gradient(135deg, var(--accent), #4f46e5);
      color: #ffffff;
      font-weight: 600;
      cursor: pointer;
      font-size: 0.86rem;
      transition: transform 0.15s ease, box-shadow 0.2s ease, filter 0.2s ease;
      box-shadow: 0 6px 20px rgba(79, 70, 229, 0.3);
    }
    .btn:hover { transform: translateY(-1px); filter: brightness(1.08); }
    .btn.secondary {
      background: rgba(255, 255, 255, 0.05);
      border-color: var(--border);
      color: #e2e8f0;
      box-shadow: none;
    }
    .btn.secondary:hover { background: rgba(255, 255, 255, 0.1); border-color: var(--border-hi); }
    .btn.emerald {
      background: linear-gradient(135deg, #10b981, #059669);
      color: #ffffff;
      box-shadow: 0 6px 20px rgba(16, 185, 129, 0.3);
    }
    .btn.danger {
      background: rgba(244, 63, 94, 0.15);
      border-color: rgba(244, 63, 94, 0.4);
      color: #fda4af;
      box-shadow: none;
    }
    .btn.danger:hover { background: rgba(244, 63, 94, 0.28); color: #fff; }
    .btn.sm { padding: 0.38rem 0.72rem; font-size: 0.77rem; border-radius: 8px; }

    /* Tables */
    table { width: 100%; border-collapse: collapse; font-size: 0.86rem; }
    th, td { text-align: left; padding: 0.72rem 0.6rem; border-bottom: 1px solid var(--border); vertical-align: middle; }
    th { color: var(--muted); font-size: 0.75rem; text-transform: uppercase; letter-spacing: 0.05em; font-weight: 600; }
    tr:last-child td { border-bottom: none; }

    code, pre { font-family: ui-monospace, Consolas, monospace; font-size: 0.82rem; }
    pre {
      background: rgba(4, 7, 15, 0.85);
      border: 1px solid var(--border);
      border-radius: 12px;
      padding: 1rem;
      overflow: auto;
      max-height: 340px;
      color: #a5f3fc;
      margin: 0.55rem 0 0;
      line-height: 1.5;
    }
    .ep {
      display: flex;
      justify-content: space-between;
      align-items: center;
      gap: 0.75rem;
      padding: 0.6rem 0.85rem;
      background: rgba(5, 8, 17, 0.65);
      border: 1px solid var(--border);
      border-radius: 11px;
      margin-bottom: 0.55rem;
    }
    .ep span { font-size: 0.78rem; font-weight: 600; color: var(--muted); min-width: 115px; }
    .ep code { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: #93c5fd; }

    /* Toast */
    .msg {
      position: fixed;
      bottom: 1.5rem;
      right: 1.5rem;
      z-index: 50;
      padding: 0.8rem 1.15rem;
      border-radius: 12px;
      font-size: 0.86rem;
      font-weight: 500;
      backdrop-filter: blur(16px);
      display: none;
      box-shadow: 0 16px 40px rgba(0, 0, 0, 0.5);
      animation: fadeUp 0.25s ease both;
    }
    .msg.ok { display: block; background: rgba(6, 78, 59, 0.9); border: 1px solid rgba(16, 185, 129, 0.5); color: #d1fae5; }
    .msg.err { display: block; background: rgba(76, 5, 25, 0.92); border: 1px solid rgba(244, 63, 94, 0.5); color: #fecdd3; }

    .auth-gate { max-width: 440px; margin: 4.5rem auto; text-align: left; }
  </style>
</head>
<body>
<header>
  <div class="brand">
    <div class="brand-icon">
      <svg width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="white" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
        <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/>
        <path d="M9 12l2 2 4-4"/>
      </svg>
    </div>
    <h1>{{.IssuerName}} <span class="pill">Identity Console</span></h1>
  </div>
  <div class="row">
    <select id="orgSwitcher" style="display:none;width:auto;padding:0.35rem 0.65rem;font-size:0.8rem" onchange="onSwitchOrg()"></select>
    <span id="authStatus" class="pill">Locked</span>
    <button id="lockBtn" class="btn secondary sm" style="display:none" onclick="lockConsole()">Lock</button>
  </div>
</header>

<main>
  <div id="toast" class="msg"></div>

  <!-- Developer OAuth Login Gate (Google / GitHub / OIDC + optional Admin Token fallback) -->
  <div id="gate" class="card auth-gate">
    <h3 style="font-size:1.35rem;margin-bottom:0.4rem">Sign in to Identity Console</h3>
    <p style="color:var(--muted);font-size:0.88rem;line-height:1.5;margin-top:0">
      Authenticate with <strong>Google</strong>, <strong>GitHub</strong>, or any configured IdP to access your Developer account &amp; Organizations.
    </p>
    <div id="providerButtons" style="margin:1.15rem 0 0.75rem"></div>
    <div class="row" style="margin-bottom:1rem">
      <button class="btn secondary" style="width:100%" onclick="openPlaygroundOnly()">Open OIDC Playground Without Signing In</button>
    </div>
    <details style="border-top:1px solid var(--border);padding-top:0.85rem">
      <summary style="cursor:pointer;font-size:0.8rem;color:var(--muted)">Bootstrap / Fallback with Admin Token</summary>
      <label for="tokenInput">Admin Bearer Token</label>
      <input id="tokenInput" type="password" placeholder="dev-admin-token" onkeydown="if(event.key==='Enter')unlockWithToken()">
      <div class="row" style="margin-top:0.75rem">
        <button class="btn secondary" style="width:100%" onclick="unlockWithToken()">Unlock with Admin Token &rarr;</button>
      </div>
    </details>
  </div>

  <!-- Main Workspace -->
  <div id="workspace" style="display:none">
    <div class="hero">
      <h2>Unified Identity &amp; Access Control</h2>
      <p>Federated OIDC / OAuth 2.0 broker with RS256 key rotation, PKCE, Device Flow, and instant Redis token revocation.</p>
    </div>

    <div class="tabs">
      <button class="tab active" data-tab="overview" onclick="switchTab('overview')">Overview</button>
      <button class="tab" data-tab="orgs" onclick="switchTab('orgs')">Organizations</button>
      <button class="tab" data-tab="clients" onclick="switchTab('clients')">OAuth2 Clients</button>
      <button class="tab" data-tab="connectors" onclick="switchTab('connectors')">Connectors (IdPs)</button>
      <button class="tab" data-tab="users" onclick="switchTab('users')">Users &amp; Sessions</button>
      <button class="tab" data-tab="playground" onclick="switchTab('playground')">OIDC Playground</button>
    </div>

    <!-- TAB 1: Overview -->
    <section id="tab-overview" class="panel active">
      <div class="stats">
        <div class="stat"><div class="stat-label">Registered Clients</div><div id="statClients" class="stat-val">&mdash;</div></div>
        <div class="stat"><div class="stat-label">Active Connectors</div><div id="statConnectors" class="stat-val">&mdash;</div></div>
        <div class="stat"><div class="stat-label">Local Users</div><div id="statUsers" class="stat-val">&mdash;</div></div>
        <div class="stat"><div class="stat-label">Active Sessions</div><div id="statSessions" class="stat-val">&mdash;</div></div>
      </div>

      <div class="card">
        <h3>OIDC / OAuth 2.0 Discovery Endpoints</h3>
        <p style="color:var(--muted);font-size:0.86rem;margin-top:0">Plug these URLs directly into NextAuth, Auth.js, Spring Security, Kubernetes, Go, Python, or any OIDC client.</p>
        <div id="endpointList"></div>
      </div>
    </section>

    <!-- TAB 1B: Organizations & Developer Team (Supabase PostgreSQL) -->
    <section id="tab-orgs" class="panel">
      <div class="grid">
        <div class="card">
          <h3>Create Organization</h3>
          <p style="color:var(--muted);font-size:0.84rem;margin-top:0">Organizations &amp; developer accounts are persisted in Supabase PostgreSQL (<code>developers</code>, <code>organizations</code>, <code>org_members</code>).</p>
          <label>Organization Name</label>
          <input id="orgName" placeholder="Acme Engineering">
          <label>Slug (optional)</label>
          <input id="orgSlug" placeholder="acme-eng">
          <div style="margin-top:1.1rem">
            <button class="btn" onclick="createOrg()">Create Organization</button>
          </div>
        </div>

        <div class="card">
          <div class="row" style="justify-content:space-between;margin-bottom:0.5rem">
            <h3 style="margin:0">Your Organizations</h3>
            <button class="btn secondary sm" onclick="loadOrgs()">Refresh</button>
          </div>
          <div style="overflow:auto">
            <table>
              <thead><tr><th>Name</th><th>Slug</th><th></th></tr></thead>
              <tbody id="orgsTable"></tbody>
            </table>
          </div>
        </div>
      </div>

      <div id="orgConfigCard" class="card" style="display:none">
        <h3>Organization Auth Config (<span id="cfgOrgTitle"></span>)</h3>
        <p style="color:var(--muted);font-size:0.84rem;margin-top:0">Saved per-organization in Supabase <code>org_configs</code> table &mdash; completely isolated from other developers.</p>
        <div class="grid">
          <div>
            <label>Brand / Frontend Name</label>
            <input id="cfgFrontendName" placeholder="Acme Auth">
            <label>Logo URL (optional)</label>
            <input id="cfgLogoURL" placeholder="https://example.com/logo.png">
            <label class="row" style="margin-top:0.85rem;cursor:pointer">
              <input id="cfgSkipApproval" type="checkbox" style="width:auto"> Skip OAuth2 Consent / Approval Screen
            </label>
          </div>
          <div>
            <label>ID Token TTL (seconds)</label>
            <input id="cfgIDTTL" type="number" value="86400">
            <label>Refresh Token TTL (seconds)</label>
            <input id="cfgRefreshTTL" type="number" value="2592000">
            <label>Allowed CORS Origins (one per line)</label>
            <textarea id="cfgOrigins" placeholder="https://app.example.com"></textarea>
          </div>
        </div>
        <div style="margin-top:1rem">
          <button class="btn" onclick="saveOrgConfig()">Save Organization Config</button>
        </div>
      </div>

      <div id="orgMembersCard" class="card" style="display:none">
        <div class="row" style="justify-content:space-between;margin-bottom:0.75rem">
          <h3 style="margin:0">Members of <span id="activeOrgTitle"></span></h3>
          <div class="row">
            <input id="inviteEmail" placeholder="teammate@company.com" style="width:230px">
            <select id="inviteRole" style="width:120px">
              <option value="member">Member</option>
              <option value="admin">Admin</option>
            </select>
            <button class="btn sm" onclick="inviteMember()">Invite</button>
          </div>
        </div>
        <div style="overflow:auto">
          <table>
            <thead><tr><th>Email</th><th>Name</th><th>Role</th><th></th></tr></thead>
            <tbody id="membersTable"></tbody>
          </table>
        </div>
      </div>
    </section>

    <!-- TAB 2: Clients -->
    <section id="tab-clients" class="panel">
      <div class="grid">
        <div class="card">
          <h3>Register OAuth2 Client</h3>
          <label>Application Name</label>
          <input id="cName" placeholder="My Web App">
          <label>Client ID (optional &mdash; auto-generated if empty)</label>
          <input id="cID" placeholder="my-web-app">
          <label>Redirect URIs (one per line)</label>
          <textarea id="cRedirects" placeholder="https://myapp.com/api/auth/callback&#10;http://localhost:3000/callback"></textarea>
          <label class="row" style="margin-top:0.85rem;cursor:pointer">
            <input id="cPublic" type="checkbox" style="width:auto"> Public Client (SPA / Mobile / CLI &mdash; PKCE, no secret)
          </label>
          <div style="margin-top:1.1rem">
            <button class="btn" onclick="createClient()">Create Client</button>
          </div>
          <pre id="createdClientOut" style="display:none"></pre>
        </div>

        <div class="card">
          <div class="row" style="justify-content:space-between;margin-bottom:0.5rem">
            <h3 style="margin:0">Registered Clients</h3>
            <button class="btn secondary sm" onclick="loadClients()">Refresh</button>
          </div>
          <div style="overflow:auto">
            <table>
              <thead><tr><th>Client</th><th>Mode</th><th>Redirect URIs</th><th></th></tr></thead>
              <tbody id="clientsTable"></tbody>
            </table>
          </div>
        </div>
      </div>
    </section>

    <!-- TAB 2B: Connectors -->
    <section id="tab-connectors" class="panel">
      <div class="grid">
        <div class="card">
          <h3>Connect Identity Provider</h3>
          <p style="color:var(--muted);font-size:0.82rem;margin-top:0">Activates immediately without restart &amp; persists to PostgreSQL when <code>DATABASE_URL</code> is configured.</p>
          <div class="ep" style="margin-bottom:0.85rem"><span>Callback URL</span><code id="connCallbackHint"></code><button class="btn secondary sm" onclick="copyText(ISSUER + '/callback')">Copy</button></div>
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
            <label class="row" style="margin-top:0.85rem;cursor:pointer">
              <input id="connLoadOrgs" type="checkbox" style="width:auto"> Map GitHub Organizations into <code>groups</code> claim
            </label>
          </div>
          <div style="margin-top:1.1rem">
            <button class="btn" onclick="createConnector()">Save &amp; Activate Connector</button>
          </div>
        </div>

        <div class="card">
          <div class="row" style="justify-content:space-between;margin-bottom:0.5rem">
            <h3 style="margin:0">Active Connectors</h3>
            <button class="btn secondary sm" onclick="loadConnectors()">Refresh</button>
          </div>
          <div style="overflow:auto">
            <table>
              <thead><tr><th>Provider</th><th>Type</th><th>Storage</th><th></th></tr></thead>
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
          <h3>Create Local User</h3>
          <label>Email</label>
          <input id="uEmail" placeholder="dev@company.com">
          <label>Display Name</label>
          <input id="uName" placeholder="Dev User">
          <label>Password</label>
          <input id="uPass" type="password" placeholder="StrongPassword123!">
          <div style="margin-top:1.1rem"><button class="btn" onclick="createUser()">Create User</button></div>
        </div>

        <div class="card">
          <h3>Manual JWT Blacklist (Redis)</h3>
          <label>JWT ID (<code>jti</code>)</label>
          <input id="blJti" placeholder="paste jti from decoded token">
          <label>TTL (seconds)</label>
          <input id="blTTL" type="number" value="3600">
          <div style="margin-top:1.1rem"><button class="btn danger" onclick="blacklistJTI()">Blacklist JWT</button></div>
        </div>
      </div>

      <div class="card">
        <div class="row" style="justify-content:space-between;margin-bottom:0.5rem">
          <h3 style="margin:0">Local Users</h3>
          <button class="btn secondary sm" onclick="loadUsers()">Refresh</button>
        </div>
        <div style="overflow:auto">
          <table>
            <thead><tr><th>Email</th><th>Name</th><th>User ID</th><th>Actions</th></tr></thead>
            <tbody id="usersTable"></tbody>
          </table>
        </div>
      </div>

      <div class="card">
        <div class="row" style="justify-content:space-between;margin-bottom:0.5rem">
          <h3 style="margin:0">Active Refresh Token Sessions</h3>
          <button class="btn secondary sm" onclick="loadSessions()">Refresh</button>
        </div>
        <div style="overflow:auto">
          <table>
            <thead><tr><th>Session ID</th><th>Client</th><th>User / Email</th><th>Provider</th><th></th></tr></thead>
            <tbody id="sessionsTable"></tbody>
          </table>
        </div>
      </div>
    </section>

    <!-- TAB 4: OIDC Playground -->
    <section id="tab-playground" class="panel">
      <div class="card">
        <h3>Interactive OIDC + PKCE (S256) Playground</h3>
        <p style="color:var(--muted);font-size:0.86rem;margin-top:0">Run a real end-to-end Authorization Code + PKCE S256 login flow right in your browser using <code>aegis-playground</code>.</p>
        <div class="row">
          <input id="pgScopes" value="openid email profile groups offline_access" style="max-width:440px">
          <button class="btn emerald" onclick="startPlaygroundLogin()">Launch PKCE Login &rarr;</button>
        </div>
      </div>

      <div id="pgResultCard" class="card" style="display:none">
        <h3>Live Token Inspector &amp; Actions</h3>
        <div class="row" style="margin-bottom:0.9rem">
          <button class="btn secondary sm" onclick="pgCallUserInfo()">GET /userinfo</button>
          <button class="btn secondary sm" onclick="pgCallIntrospect()">POST /introspect</button>
          <button class="btn secondary sm" onclick="pgRefresh()">Rotate Refresh Token</button>
          <button class="btn danger sm" onclick="pgRevokeAccess()">POST /revoke (Blacklist JWT)</button>
          <button class="btn danger sm" onclick="pgLogoutAll()">POST /logout (All Devices)</button>
        </div>
        <label>Decoded ID Token Claims</label>
        <pre id="pgDecodedID"></pre>
        <label>Action Response / Raw Payload</label>
        <pre id="pgActionOut"></pre>
      </div>
    </section>
  </div>
</main>

<script>
const ISSUER = {{.IssuerURL}} || window.location.origin;
let adminToken = sessionStorage.getItem("aegis_console_token") || "";
let currentDev = null;
let activeOrgID = "";
let pgTokens = JSON.parse(sessionStorage.getItem("aegis_pg_tokens") || "null");

function toast(msg, isErr) {
  const el = document.getElementById("toast");
  el.textContent = msg;
  el.className = "msg " + (isErr ? "err" : "ok");
  setTimeout(() => { el.className = "msg"; }, 4200);
}

async function api(path, opts = {}) {
  const headers = Object.assign({ "Content-Type": "application/json" }, opts.headers || {});
  if (adminToken) headers["Authorization"] = "Bearer " + adminToken;
  if (activeOrgID) headers["X-Org-ID"] = activeOrgID;
  const res = await fetch("/console/api" + path, Object.assign({}, opts, { headers }));
  if (res.status === 204) return null;
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || ("HTTP " + res.status));
  return data;
}

async function loadLoginProviders() {
  try {
    const res = await fetch("/console/providers");
    const data = await res.json();
    const list = data.providers || [];
    const wrap = document.getElementById("providerButtons");
    if (!list.length) {
      wrap.innerHTML = '<p style="color:var(--muted);font-size:0.84rem">No OAuth providers configured yet. Sign in with Admin Token below to add Google or GitHub.</p>';
      return;
    }
    wrap.innerHTML = list.map(p =>
      '<button class="btn" style="width:100%;margin-bottom:0.6rem;display:flex;justify-content:space-between;align-items:center" onclick="startConsoleOAuthLogin(\'' + esc(p.id) + '\')">' +
      '<span>Continue with ' + esc(p.name) + '</span><span>&rarr;</span></button>'
    ).join("");
  } catch {}
}

async function startConsoleOAuthLogin(connectorID) {
  const rand = crypto.getRandomValues(new Uint8Array(32));
  const verifier = b64url(rand);
  const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(verifier));
  const challenge = b64url(digest);
  const state = b64url(crypto.getRandomValues(new Uint8Array(12)));
  sessionStorage.setItem("aegis_pg_verifier", verifier);
  sessionStorage.setItem("aegis_pg_state", state);
  sessionStorage.setItem("aegis_oauth_mode", "console_login");

  const params = new URLSearchParams({
    client_id: "aegis-playground",
    redirect_uri: window.location.origin + "/console/callback",
    response_type: "code",
    scope: "openid email profile groups federated:id offline_access",
    connector_id: connectorID,
    state: state,
    nonce: b64url(crypto.getRandomValues(new Uint8Array(12))),
    code_challenge: challenge,
    code_challenge_method: "S256"
  });
  window.location.href = "/auth?" + params.toString();
}

async function unlockWithToken() {
  adminToken = document.getElementById("tokenInput").value.trim();
  try {
    const me = await api("/me");
    currentDev = me.developer;
    sessionStorage.setItem("aegis_console_token", adminToken);
    enterWorkspace(true);
    toast("Signed in as " + (currentDev.email || "Admin"), false);
  } catch (e) {
    adminToken = "";
    toast("Authentication failed: " + e.message, true);
  }
}

function openPlaygroundOnly() {
  enterWorkspace(false);
  switchTab("playground");
}

function lockConsole() {
  adminToken = "";
  currentDev = null;
  sessionStorage.removeItem("aegis_console_token");
  document.getElementById("workspace").style.display = "none";
  document.getElementById("gate").style.display = "block";
  const st = document.getElementById("authStatus");
  st.className = "pill";
  st.textContent = "Locked";
  document.getElementById("lockBtn").style.display = "none";
  loadLoginProviders();
}

function enterWorkspace(unlocked) {
  document.getElementById("gate").style.display = "none";
  document.getElementById("workspace").style.display = "block";
  const st = document.getElementById("authStatus");
  if (unlocked) {
    st.className = "pill live";
    const label = currentDev && currentDev.email ? currentDev.email + " (" + currentDev.provider + ")" : "Authenticated";
    st.innerHTML = '<span class="dot"></span> ' + esc(label);
  } else {
    st.className = "pill";
    st.textContent = "Playground Mode";
  }
  document.getElementById("lockBtn").style.display = "inline-block";
  renderEndpoints();
  if (unlocked) {
    loadOrgs();
    loadClients();
    loadConnectors();
    loadUsers();
    loadSessions();
  }
  const cbHint = document.getElementById("connCallbackHint");
  if (cbHint) cbHint.textContent = ISSUER + "/callback";
  onConnTypeChange();
}

async function loadOrgs() {
  try {
    const data = await api("/orgs");
    const list = data.organizations || [];
    const switcher = document.getElementById("orgSwitcher");
    if (list.length) {
      switcher.style.display = "inline-block";
      switcher.innerHTML = list.map(o => '<option value="' + esc(o.id) + '">' + esc(o.name) + '</option>').join("");
      if (!activeOrgID || !list.some(o => o.id === activeOrgID)) {
        activeOrgID = list[0].id;
      }
      switcher.value = activeOrgID;
    } else {
      switcher.style.display = "none";
    }
    const rows = list.map(o =>
      '<tr><td><strong>' + esc(o.name) + '</strong></td><td><code>' + esc(o.slug) + '</code></td>' +
      '<td><button class="btn secondary sm" onclick="selectOrg(\'' + esc(o.id) + '\', \'' + esc(o.name) + '\')">Manage</button></td></tr>'
    ).join("");
    document.getElementById("orgsTable").innerHTML = rows || '<tr><td colspan="3" style="color:var(--muted)">No organizations yet</td></tr>';
    if (list.length) {
      const cur = list.find(o => o.id === activeOrgID) || list[0];
      selectOrg(cur.id, cur.name);
    }
  } catch (e) { toast(e.message, true); }
}

function onSwitchOrg() {
  const sw = document.getElementById("orgSwitcher");
  activeOrgID = sw.value;
  const name = sw.options[sw.selectedIndex] ? sw.options[sw.selectedIndex].text : activeOrgID;
  selectOrg(activeOrgID, name);
  loadClients();
  loadUsers();
  toast("Switched workspace to " + name, false);
}

async function createOrg() {
  try {
    const org = await api("/orgs", {
      method: "POST",
      body: JSON.stringify({
        name: document.getElementById("orgName").value.trim(),
        slug: document.getElementById("orgSlug").value.trim()
      })
    });
    document.getElementById("orgName").value = "";
    document.getElementById("orgSlug").value = "";
    toast("Organization created: " + org.name, false);
    loadOrgs();
    selectOrg(org.id, org.name);
  } catch (e) { toast(e.message, true); }
}

async function selectOrg(id, name) {
  activeOrgID = id;
  const sw = document.getElementById("orgSwitcher");
  if (sw && sw.value !== id) sw.value = id;
  document.getElementById("activeOrgTitle").textContent = name;
  document.getElementById("cfgOrgTitle").textContent = name;
  document.getElementById("orgMembersCard").style.display = "block";
  document.getElementById("orgConfigCard").style.display = "block";
  loadOrgConfig(id);
  try {
    const data = await api("/orgs/" + encodeURIComponent(id) + "/members");
    const rows = (data.members || []).map(m =>
      '<tr><td>' + esc(m.email) + '</td><td>' + esc(m.name) + '</td><td><span class="pill">' + esc(m.role) + '</span></td>' +
      '<td><button class="btn danger sm" onclick="removeMember(\'' + esc(m.developer_id) + '\')">Remove</button></td></tr>'
    ).join("");
    document.getElementById("membersTable").innerHTML = rows || '<tr><td colspan="4" style="color:var(--muted)">No members</td></tr>';
  } catch (e) { toast(e.message, true); }
}

async function loadOrgConfig(orgID) {
  try {
    const cfg = await api("/orgs/" + encodeURIComponent(orgID) + "/config");
    document.getElementById("cfgFrontendName").value = cfg.frontend_name || "";
    document.getElementById("cfgLogoURL").value = cfg.logo_url || "";
    document.getElementById("cfgSkipApproval").checked = !!cfg.skip_approval_screen;
    document.getElementById("cfgIDTTL").value = cfg.id_token_ttl_seconds || 86400;
    document.getElementById("cfgRefreshTTL").value = cfg.refresh_token_ttl_seconds || 2592000;
    document.getElementById("cfgOrigins").value = (cfg.allowed_origins || []).join("\n");
  } catch (e) { toast(e.message, true); }
}

async function saveOrgConfig() {
  if (!activeOrgID) return;
  const origins = document.getElementById("cfgOrigins").value.split(/\r?\n/).map(s => s.trim()).filter(Boolean);
  try {
    await api("/orgs/" + encodeURIComponent(activeOrgID) + "/config", {
      method: "PUT",
      body: JSON.stringify({
        frontend_name: document.getElementById("cfgFrontendName").value.trim(),
        logo_url: document.getElementById("cfgLogoURL").value.trim(),
        skip_approval_screen: document.getElementById("cfgSkipApproval").checked,
        id_token_ttl_seconds: parseInt(document.getElementById("cfgIDTTL").value || "86400", 10),
        refresh_token_ttl_seconds: parseInt(document.getElementById("cfgRefreshTTL").value || "2592000", 10),
        allowed_origins: origins
      })
    });
    toast("Organization config saved to Supabase!", false);
  } catch (e) { toast(e.message, true); }
}

async function inviteMember() {
  if (!activeOrgID) return;
  try {
    await api("/orgs/" + encodeURIComponent(activeOrgID) + "/members", {
      method: "POST",
      body: JSON.stringify({
        email: document.getElementById("inviteEmail").value.trim(),
        role: document.getElementById("inviteRole").value
      })
    });
    document.getElementById("inviteEmail").value = "";
    toast("Developer invited to organization", false);
    selectOrg(activeOrgID, document.getElementById("activeOrgTitle").textContent);
  } catch (e) { toast(e.message, true); }
}

async function removeMember(devID) {
  if (!activeOrgID) return;
  try {
    await api("/orgs/" + encodeURIComponent(activeOrgID) + "/members/" + encodeURIComponent(devID), { method: "DELETE" });
    toast("Member removed", false);
    selectOrg(activeOrgID, document.getElementById("activeOrgTitle").textContent);
  } catch (e) { toast(e.message, true); }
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
  navigator.clipboard.writeText(txt).then(() => toast("Copied to clipboard", false));
}

async function loadClients() {
  try {
    const data = await api("/clients");
    const list = data.clients || [];
    document.getElementById("statClients").textContent = list.length;
    const rows = list.map(c =>
      '<tr><td><strong>' + esc(c.id) + '</strong><br><span style="color:var(--muted);font-size:.8rem">' + esc(c.name) + '</span></td>' +
      '<td>' + (c.public ? '<span class="pill">Public / PKCE</span>' : '<span class="pill">Confidential</span>') + '</td>' +
      '<td><code>' + esc((c.redirect_uris || []).join("\n")) + '</code></td>' +
      '<td><button class="btn danger sm" onclick="deleteClient(\'' + esc(c.id) + '\')">Delete</button></td></tr>'
    ).join("");
    document.getElementById("clientsTable").innerHTML = rows || '<tr><td colspan="4" style="color:var(--muted)">No clients registered</td></tr>';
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
    const list = data.connectors || [];
    document.getElementById("statConnectors").textContent = list.length;
    const rows = list.map(c =>
      '<tr><td><strong>' + esc(c.id) + '</strong><br><span style="color:var(--muted);font-size:.8rem">' + esc(c.name) + '</span></td>' +
      '<td><span class="pill">' + esc(c.type) + '</span></td>' +
      '<td>' + (c.persistent ? '<span class="pill live">Persisted</span>' : '<span class="pill">Static</span>') + '</td>' +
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
    toast("Connector activated: " + created.id, false);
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
    const list = data.passwords || [];
    document.getElementById("statUsers").textContent = list.length;
    const rows = list.map(u =>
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
    const list = data.refresh_tokens || [];
    document.getElementById("statSessions").textContent = list.length;
    const rows = list.map(s =>
      '<tr><td><code>' + esc(s.id) + '</code></td><td>' + esc(s.client_id) + '</td><td>' + esc(s.email || s.user_id) + '</td><td><span class="pill">' + esc(s.connector_id) + '</span></td>' +
      '<td><button class="btn danger sm" onclick="revokeSession(\'' + esc(s.id) + '\')">Revoke</button></td></tr>'
    ).join("");
    document.getElementById("sessionsTable").innerHTML = rows || '<tr><td colspan="5" style="color:var(--muted)">No active refresh tokens</td></tr>';
  } catch (e) { toast(e.message, true); }
}

async function revokeSession(id) {
  try {
    await api("/refresh-tokens/" + encodeURIComponent(id), { method: "DELETE" });
    toast("Revoked session " + id, false);
    loadSessions();
  } catch (e) { toast(e.message, true); }
}

async function revokeAllUser(uid) {
  try {
    const res = await api("/users/" + encodeURIComponent(uid) + "/revoke-all", { method: "POST" });
    toast("Global logout complete (" + res.revoked_refresh_tokens + " sessions revoked)", false);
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
    toast("JWT blacklisted", false);
  } catch (e) { toast(e.message, true); }
}

// --- OIDC PKCE Playground ---

function b64url(bytes) {
  return btoa(String.fromCharCode(...new Uint8Array(bytes))).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

async function startPlaygroundLogin() {
  sessionStorage.setItem("aegis_oauth_mode", "playground");
  const rand = crypto.getRandomValues(new Uint8Array(32));
  const verifier = b64url(rand);
  const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(verifier));
  const challenge = b64url(digest);
  const state = b64url(crypto.getRandomValues(new Uint8Array(12)));
  sessionStorage.setItem("aegis_pg_verifier", verifier);
  sessionStorage.setItem("aegis_pg_state", state);

  const scopes = document.getElementById("pgScopes").value.trim() || "openid email profile";
  const params = new URLSearchParams({
    client_id: "aegis-playground",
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
  sessionStorage.setItem("aegis_pg_tokens", JSON.stringify(tok));
  document.getElementById("pgResultCard").style.display = "block";
  document.getElementById("pgDecodedID").textContent = JSON.stringify(decodeJWT(tok.id_token || tok.access_token || ""), null, 2);
  document.getElementById("pgActionOut").textContent = JSON.stringify(extraOut || tok, null, 2);
}

async function handlePendingPlaygroundCallback() {
  const raw = sessionStorage.getItem("aegis_pg_callback");
  if (!raw) return;
  sessionStorage.removeItem("aegis_pg_callback");
  const mode = sessionStorage.getItem("aegis_oauth_mode") || "playground";
  sessionStorage.removeItem("aegis_oauth_mode");
  const cb = JSON.parse(raw);
  if (cb.error) {
    toast("OIDC error: " + cb.error + " " + (cb.error_description || ""), true);
    return;
  }
  const verifier = sessionStorage.getItem("aegis_pg_verifier") || "";
  const body = new URLSearchParams({
    grant_type: "authorization_code",
    client_id: "aegis-playground",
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
  if (mode === "console_login") {
    adminToken = tok.access_token;
    sessionStorage.setItem("aegis_console_token", adminToken);
    try {
      const me = await api("/me");
      currentDev = me.developer;
      enterWorkspace(true);
      toast("Signed in via " + (currentDev.provider || "OIDC") + " as " + currentDev.email, false);
      return;
    } catch (e) {
      toast("Console auth failed: " + e.message, true);
    }
  }
  toast("OIDC PKCE login succeeded!", false);
}

async function pgCallUserInfo() {
  const res = await fetch("/userinfo", { headers: { Authorization: "Bearer " + pgTokens.access_token } });
  document.getElementById("pgActionOut").textContent = "HTTP " + res.status + "\n" + JSON.stringify(await res.json(), null, 2);
}

async function pgCallIntrospect() {
  const body = new URLSearchParams({ client_id: "aegis-playground", token: pgTokens.access_token });
  const res = await fetch("/introspect", { method: "POST", body });
  document.getElementById("pgActionOut").textContent = "HTTP " + res.status + "\n" + JSON.stringify(await res.json(), null, 2);
}

async function pgRefresh() {
  if (!pgTokens.refresh_token) return toast("No refresh_token (include offline_access scope)", true);
  const body = new URLSearchParams({ grant_type: "refresh_token", client_id: "aegis-playground", refresh_token: pgTokens.refresh_token });
  const res = await fetch("/token", { method: "POST", body });
  const data = await res.json();
  if (res.ok) showPlaygroundTokens(data);
  else document.getElementById("pgActionOut").textContent = "HTTP " + res.status + "\n" + JSON.stringify(data, null, 2);
}

async function pgRevokeAccess() {
  const body = new URLSearchParams({ client_id: "aegis-playground", token: pgTokens.access_token, token_type_hint: "access_token" });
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
  await loadLoginProviders();
  await handlePendingPlaygroundCallback();
  if (adminToken && !currentDev) {
    try {
      const me = await api("/me");
      currentDev = me.developer;
      enterWorkspace(true);
    } catch { adminToken = ""; }
  }
  if (window.location.hash === "#playground") {
    if (document.getElementById("workspace").style.display === "none") enterWorkspace(false);
    switchTab("playground");
  }
  if (pgTokens) showPlaygroundTokens(pgTokens);
})();
</script>
</body>
</html>`))
