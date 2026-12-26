package console

import "html/template"

var consoleTmpl = template.Must(template.New("console").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{{.IssuerName}} — Identity Console</title>
  <style>
    /* Classic Dex (dexidp/dex) clean light enterprise theme */
    :root {
      --bg: #efefef;
      --surface: #ffffff;
      --surface-alt: #fafafa;
      --border: #dcdcdc;
      --border-strong: #c4c4c4;
      --text: #222222;
      --muted: #666666;
      --accent: #3399ff;
      --accent-hover: #2186eb;
      --emerald: #4caf50;
      --danger: #d9534f;
    }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      min-height: 100vh;
      font-family: "Source Sans Pro", "Segoe UI", -apple-system, BlinkMacSystemFont, Roboto, Helvetica, Arial, sans-serif;
      background-color: var(--bg);
      color: var(--text);
      -webkit-font-smoothing: antialiased;
    }

    /* Clean Dex Top Navbar */
    header {
      position: sticky;
      top: 0;
      z-index: 20;
      display: flex;
      align-items: center;
      justify-content: space-between;
      height: 56px;
      padding: 0 24px;
      background-color: #ffffff;
      border-bottom: 1px solid #e0e0e0;
      box-shadow: 0 2px 4px rgba(0, 0, 0, 0.04);
    }
    .brand {
      display: flex;
      align-items: center;
      gap: 10px;
    }
    .brand-icon {
      width: 28px;
      height: 28px;
      display: flex;
      align-items: center;
      justify-content: center;
    }
    header h1 {
      margin: 0;
      font-size: 17px;
      font-weight: 600;
      color: #222222;
      display: flex;
      align-items: center;
      gap: 8px;
    }
    .pill {
      display: inline-flex;
      align-items: center;
      gap: 6px;
      font-size: 12px;
      font-weight: 600;
      padding: 3px 10px;
      border-radius: 3px;
      background-color: #f3f4f6;
      border: 1px solid #d8dce0;
      color: #4b5563;
    }
    .pill.live {
      background-color: #e8f5e9;
      border-color: #a5d6a7;
      color: #2e7d32;
    }
    .dot {
      width: 7px;
      height: 7px;
      border-radius: 50%;
      background-color: #4caf50;
    }

    main {
      max-width: 1080px;
      margin: 28px auto;
      padding: 0 20px 48px;
    }

    /* Clean Section Header */
    .hero {
      margin-bottom: 20px;
    }
    .hero h2 {
      margin: 0 0 4px;
      font-size: 22px;
      font-weight: 500;
      color: #222222;
    }
    .hero p {
      margin: 0;
      font-size: 14px;
      color: var(--muted);
    }

    /* Classic Underline Navigation Tabs */
    .tabs {
      display: flex;
      gap: 4px;
      margin-bottom: 20px;
      border-bottom: 1px solid #d8d8d8;
      flex-wrap: wrap;
    }
    .tab {
      padding: 10px 16px;
      border: none;
      border-bottom: 2px solid transparent;
      background: transparent;
      color: #555555;
      cursor: pointer;
      font-weight: 600;
      font-size: 14px;
      margin-bottom: -1px;
      transition: color 0.15s ease, border-color 0.15s ease;
    }
    .tab:hover { color: #222222; }
    .tab.active {
      color: var(--accent);
      border-bottom-color: var(--accent);
    }

    .panel { display: none; }
    .panel.active { display: block; }

    /* Crisp Dex White Cards */
    .card {
      background-color: var(--surface);
      border: 1px solid var(--border);
      border-radius: 4px;
      padding: 22px 24px;
      margin-bottom: 18px;
      box-shadow: 0 2px 6px rgba(0, 0, 0, 0.05);
    }
    .card h3 {
      margin: 0 0 12px;
      font-size: 16px;
      font-weight: 600;
      color: #222222;
    }
    .grid {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(320px, 1fr));
      gap: 18px;
    }
    .stats {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
      gap: 14px;
      margin-bottom: 18px;
    }
    .stat {
      background-color: #ffffff;
      border: 1px solid var(--border);
      border-radius: 4px;
      padding: 16px 18px;
      box-shadow: 0 1px 3px rgba(0, 0, 0, 0.04);
    }
    .stat-label { font-size: 12px; color: var(--muted); text-transform: uppercase; letter-spacing: 0.04em; font-weight: 600; }
    .stat-val { font-size: 24px; font-weight: 600; margin-top: 4px; color: #222222; }

    /* Form Controls */
    label {
      display: block;
      font-size: 13px;
      font-weight: 600;
      color: #444444;
      margin: 12px 0 5px;
    }
    input, textarea, select {
      width: 100%;
      padding: 8px 11px;
      border-radius: 4px;
      border: 1px solid #cccccc;
      background-color: #ffffff;
      color: #333333;
      font-size: 14px;
      outline: none;
      transition: border-color 0.15s ease, box-shadow 0.15s ease;
    }
    input:focus, textarea:focus, select:focus {
      border-color: var(--accent);
      box-shadow: 0 0 0 2px rgba(51, 153, 255, 0.2);
    }
    textarea { min-height: 76px; font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 13px; }

    .row { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }

    /* Classic Dex Flat Buttons */
    .btn {
      padding: 8px 14px;
      border-radius: 4px;
      border: 1px solid #2684e5;
      background-color: var(--accent);
      color: #ffffff;
      font-weight: 600;
      cursor: pointer;
      font-size: 13.5px;
      text-decoration: none;
      display: inline-flex;
      align-items: center;
      justify-content: center;
      gap: 6px;
      transition: background-color 0.15s ease, border-color 0.15s ease;
    }
    .btn:hover { background-color: var(--accent-hover); border-color: #1a73cc; }
    .btn.secondary {
      background-color: #ffffff;
      border-color: #cccccc;
      color: #333333;
    }
    .btn.secondary:hover { background-color: #f5f5f5; border-color: #aaaaaa; }
    .btn.emerald {
      background-color: #4caf50;
      border-color: #43a047;
      color: #ffffff;
    }
    .btn.emerald:hover { background-color: #43a047; }
    .btn.danger {
      background-color: #ffffff;
      border-color: #e5a3a1;
      color: #c9302c;
    }
    .btn.danger:hover { background-color: #fcebea; border-color: #d9534f; }
    .btn.sm { padding: 5px 10px; font-size: 12px; }

    /* Clean Enterprise Tables */
    table { width: 100%; border-collapse: collapse; font-size: 13.5px; }
    th, td { text-align: left; padding: 10px 8px; border-bottom: 1px solid #e6e6e6; vertical-align: middle; }
    th { background-color: #fafafa; color: #555555; font-size: 12px; text-transform: uppercase; letter-spacing: 0.04em; font-weight: 600; }
    tr:last-child td { border-bottom: none; }

    code, pre { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 12.5px; }
    code { background-color: #f3f4f6; padding: 1px 5px; border-radius: 3px; color: #1f2328; }
    pre {
      background-color: #f6f8fa;
      border: 1px solid #d8dee4;
      border-radius: 4px;
      padding: 12px 14px;
      overflow: auto;
      max-height: 340px;
      color: #1f2328;
      margin: 8px 0 0;
      line-height: 1.5;
    }
    .ep {
      display: flex;
      justify-content: space-between;
      align-items: center;
      gap: 10px;
      padding: 8px 12px;
      background-color: #fafafa;
      border: 1px solid #e4e4e4;
      border-radius: 4px;
      margin-bottom: 8px;
    }
    .ep span { font-size: 12.5px; font-weight: 600; color: #555555; min-width: 115px; }
    .ep code { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; background: transparent; padding: 0; color: #0969da; }

    /* Toast */
    .msg {
      position: fixed;
      bottom: 20px;
      right: 20px;
      z-index: 50;
      padding: 10px 16px;
      border-radius: 4px;
      font-size: 13.5px;
      font-weight: 500;
      display: none;
      box-shadow: 0 4px 12px rgba(0, 0, 0, 0.15);
    }
    .msg.ok { display: block; background-color: #e8f5e9; border: 1px solid #a5d6a7; color: #1b5e20; }
    .msg.err { display: block; background-color: #fcebea; border: 1px solid #f5c6cb; color: #a94442; }

    .auth-gate { max-width: 460px; margin: 56px auto; text-align: left; }
  </style>
</head>
<body>
<header>
  <div class="brand">
    <div class="brand-icon">
      <svg width="26" height="26" viewBox="0 0 32 32" fill="none" xmlns="http://www.w3.org/2000/svg">
        <polygon points="16,2 29,9.5 29,22.5 16,30 3,22.5 3,9.5" fill="#3399ff"/>
        <polygon points="16,7 24,11.6 24,20.4 16,25 8,20.4 8,11.6" fill="#ffffff" fill-opacity="0.22"/>
        <path d="M12 16.5L15 19.5L21 13" stroke="#ffffff" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round"/>
      </svg>
    </div>
    <h1>{{.IssuerName}} <span class="pill">Console</span></h1>
  </div>
  <div class="row">
    <button class="btn secondary sm" onclick="openDocsView()">Docs &amp; Guide</button>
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
      <input id="tokenInput" type="password" placeholder="Enter your ADMIN_TOKEN" onkeydown="if(event.key==='Enter')unlockWithToken()">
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
      <button class="tab" data-tab="docs" onclick="switchTab('docs')">Documentation &amp; Guide</button>
      <button id="tabBtnMonitoring" class="tab" data-tab="monitoring" style="display:none" onclick="switchTab('monitoring')">Monitoring (Owner)</button>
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
            <p style="color:var(--muted);font-size:0.78rem;margin:0.45rem 0 0">Note: Per-organization overrides are persisted in the database for future per-tenant runtime enforcement; global server defaults currently apply to OIDC token minting.</p>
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

    <!-- TAB 4B: Documentation & Implementation Guides (Publicly accessible) -->
    <section id="tab-docs" class="panel">
      <div class="grid">
        <div class="card">
          <div class="row" style="justify-content:space-between;margin-bottom:0.5rem">
            <h3 style="margin:0">Implementation Guide (Code Snippets)</h3>
            <button class="btn secondary sm" onclick="copyText(document.getElementById('docSnippetCode').textContent)">Copy Code</button>
          </div>
          <p style="color:var(--muted);font-size:0.84rem;margin-top:0">Ready-to-paste integration code pre-filled with your live Issuer URL.</p>
          <div class="row" style="margin-bottom:0.75rem">
            <select id="docFramework" style="max-width:260px" onchange="renderDocSnippet()">
              <option value="nextjs">Next.js (Auth.js / NextAuth)</option>
              <option value="express">Node.js / Express (Verify Webhook)</option>
              <option value="go">Go (OIDC + /webhook/verify)</option>
              <option value="fastapi">Python / FastAPI (Bearer Verify)</option>
              <option value="nginx">Nginx (auth_request Gateway)</option>
              <option value="grpc">gRPC (/api.Aegis/VerifyToken)</option>
            </select>
            <input id="docClientID" placeholder="client_id (e.g. my-app)" style="max-width:200px" oninput="renderDocSnippet()">
          </div>
          <pre id="docSnippetCode"></pre>
        </div>

        <div class="card">
          <div class="row" style="justify-content:space-between;margin-bottom:0.5rem">
            <h3 style="margin:0">MCP Server for AI Agents (<code>/mcp</code>)</h3>
            <button class="btn secondary sm" onclick="copyText(document.getElementById('docMcpJson').textContent)">Copy JSON</button>
          </div>
          <p style="color:var(--muted);font-size:0.84rem;margin-top:0">Connect <strong>Cursor, Antigravity, or Claude Code</strong> directly to this server (zero local build) to auto-create clients, sync RBAC permissions, configure Google/GitHub, and register webhooks.</p>
          <pre id="docMcpJson"></pre>
          <div style="margin-top:0.85rem;font-size:0.8rem;color:var(--muted)">
            <strong>11 Built-in Tools:</strong>
            <code>get_oidc_discovery</code>, <code>setup_app_client</code>, <code>list_clients</code>, <code>delete_client</code>, <code>get_service_permissions</code>, <code>configure_service_permissions</code>, <code>create_local_user</code>, <code>configure_connector</code>, <code>register_webhook</code>, <code>verify_token</code>, <code>generate_integration_snippet</code>
          </div>
        </div>
      </div>

      <div class="card">
        <div class="row" style="justify-content:space-between;margin-bottom:0.75rem">
          <div class="row">
            <h3 style="margin:0">Full Documentation Reference</h3>
            <button class="btn secondary sm" onclick="loadDocMarkdown('ai')">AI_GUIDE.md</button>
            <button class="btn secondary sm" onclick="loadDocMarkdown('mcp')">MCP_GUIDE.md</button>
          </div>
          <button class="btn sm" onclick="copyText(document.getElementById('docMarkdownOut').textContent)">Copy Full Markdown</button>
        </div>
        <pre id="docMarkdownOut" style="max-height:520px;white-space:pre-wrap">Loading documentation...</pre>
      </div>
    </section>

    <!-- TAB 5: Super-Admin Only Monitoring Dashboard -->
    <section id="tab-monitoring" class="panel">
      <div class="card">
        <div class="row" style="justify-content:space-between">
          <div>
            <h3 style="margin:0 0 0.25rem">Live Production Telemetry</h3>
            <div class="row" style="font-size:0.8rem">
              <span id="monStorageBadge" class="pill">Storage: &mdash;</span>
              <span id="monRedisBadge" class="pill">Redis: &mdash;</span>
              <span id="monUptimeBadge" class="pill">Uptime: &mdash;</span>
            </div>
          </div>
          <div class="row">
            <label class="row" style="margin:0;font-size:0.8rem;cursor:pointer">
              <input id="monAutoRefresh" type="checkbox" checked style="width:auto"> Auto (5s)
            </label>
            <button class="btn secondary sm" onclick="loadMonitoring()">Refresh</button>
            <a class="btn secondary sm" href="/metrics" target="_blank" style="text-decoration:none">Raw /metrics</a>
            <button class="btn sm" onclick="downloadMonitoringJSON()">Export JSON</button>
          </div>
        </div>
      </div>

      <div class="stats">
        <div class="stat"><div class="stat-label">Total HTTP Requests</div><div id="mTotalReq" class="stat-val">0</div></div>
        <div class="stat"><div class="stat-label">Total gRPC Calls</div><div id="mGRPCTotal" class="stat-val">0</div></div>
        <div class="stat"><div class="stat-label">P95 Latency</div><div id="mP95" class="stat-val">0 ms</div></div>
        <div class="stat"><div class="stat-label">In-Flight</div><div id="mInFlight" class="stat-val">0</div></div>
        <div class="stat"><div class="stat-label">Rate Limited (429)</div><div id="mRate429" class="stat-val">0</div></div>
        <div class="stat"><div class="stat-label">Goroutines</div><div id="mGoroutines" class="stat-val">0</div></div>
        <div class="stat"><div class="stat-label">Heap Memory</div><div id="mHeap" class="stat-val">0 MB</div></div>
      </div>

      <div class="grid">
        <div class="card">
          <h3>Request Throughput Trend (Live)</h3>
          <svg id="monSparkline" viewBox="0 0 420 110" style="width:100%;height:120px;background:rgba(4,7,15,0.65);border:1px solid var(--border);border-radius:12px"></svg>
          <p id="monAvgNote" style="color:var(--muted);font-size:0.78rem;margin:0.5rem 0 0">Collecting samples every 5 seconds...</p>
        </div>

        <div class="card">
          <h3>Latency Distribution (Histogram)</h3>
          <div id="monLatencyBars"></div>
        </div>
      </div>

      <div class="card">
        <h3>Traffic Breakdown by Route &amp; Status</h3>
        <div style="overflow:auto">
          <table>
            <thead><tr><th>Method</th><th>Route</th><th>Status</th><th>Requests</th><th style="width:30%">Share</th></tr></thead>
            <tbody id="monRoutesTable"></tbody>
          </table>
        </div>
      </div>

      <div class="card">
        <div class="row" style="justify-content:space-between;margin-bottom:0.5rem">
          <h3 style="margin:0">gRPC RPC Telemetry (<code>/api.Aegis/*</code>)</h3>
          <span id="monGRPCAvgBadge" class="pill">Avg gRPC latency: 0 ms</span>
        </div>
        <div style="overflow:auto">
          <table>
            <thead><tr><th>RPC Method</th><th>gRPC Status</th><th>Calls</th><th style="width:30%">Share</th></tr></thead>
            <tbody id="monGRPCTable"></tbody>
          </table>
        </div>
      </div>
    </section>

    <!-- TAB 4B: Documentation & Implementation Guides (Publicly accessible) -->
    <section id="tab-docs" class="panel">
      <div class="grid">
        <div class="card">
          <div class="row" style="justify-content:space-between;margin-bottom:0.5rem">
            <h3 style="margin:0">Implementation Guide (Code Snippets)</h3>
            <button class="btn secondary sm" onclick="copyText(document.getElementById('docSnippetCode').textContent)">Copy Code</button>
          </div>
          <p style="color:var(--muted);font-size:0.84rem;margin-top:0">Ready-to-paste integration code pre-filled with your live Issuer URL.</p>
          <div class="row" style="margin-bottom:0.75rem">
            <select id="docFramework" style="max-width:260px" onchange="renderDocSnippet()">
              <option value="nextjs">Next.js (Auth.js / NextAuth)</option>
              <option value="express">Node.js / Express (Verify Webhook)</option>
              <option value="go">Go (OIDC + /webhook/verify)</option>
              <option value="fastapi">Python / FastAPI (Bearer Verify)</option>
              <option value="nginx">Nginx (auth_request Gateway)</option>
              <option value="grpc">gRPC (/api.Aegis/VerifyToken)</option>
            </select>
            <input id="docClientID" placeholder="client_id (e.g. my-app)" style="max-width:200px" oninput="renderDocSnippet()">
          </div>
          <pre id="docSnippetCode"></pre>
        </div>

        <div class="card">
          <div class="row" style="justify-content:space-between;margin-bottom:0.5rem">
            <h3 style="margin:0">MCP Server for AI Agents (<code>/mcp</code>)</h3>
            <button class="btn secondary sm" onclick="copyText(document.getElementById('docMcpJson').textContent)">Copy JSON</button>
          </div>
          <p style="color:var(--muted);font-size:0.84rem;margin-top:0">Connect <strong>Cursor, Antigravity, or Claude Code</strong> directly to this server (zero local build) to auto-create clients, sync RBAC permissions, configure Google/GitHub, and register webhooks.</p>
          <pre id="docMcpJson"></pre>
          <div style="margin-top:0.85rem;font-size:0.8rem;color:var(--muted)">
            <strong>11 Built-in Tools:</strong>
            <code>get_oidc_discovery</code>, <code>setup_app_client</code>, <code>list_clients</code>, <code>delete_client</code>, <code>get_service_permissions</code>, <code>configure_service_permissions</code>, <code>create_local_user</code>, <code>configure_connector</code>, <code>register_webhook</code>, <code>verify_token</code>, <code>generate_integration_snippet</code>
          </div>
        </div>
      </div>

      <div class="card">
        <div class="row" style="justify-content:space-between;margin-bottom:0.75rem">
          <div class="row">
            <h3 style="margin:0">Full Documentation Reference</h3>
            <button class="btn secondary sm" onclick="loadDocMarkdown('ai')">AI_GUIDE.md</button>
            <button class="btn secondary sm" onclick="loadDocMarkdown('mcp')">MCP_GUIDE.md</button>
          </div>
          <button class="btn sm" onclick="copyText(document.getElementById('docMarkdownOut').textContent)">Copy Full Markdown</button>
        </div>
        <pre id="docMarkdownOut" style="max-height:520px;white-space:pre-wrap">Loading documentation...</pre>
      </div>
    </section>

    <!-- TAB 5: Super-Admin Only Monitoring Dashboard -->
    <section id="tab-monitoring" class="panel">
      <div class="card">
        <div class="row" style="justify-content:space-between">
          <div>
            <h3 style="margin:0 0 0.25rem">Live Production Telemetry</h3>
            <div class="row" style="font-size:0.8rem">
              <span id="monStorageBadge" class="pill">Storage: &mdash;</span>
              <span id="monRedisBadge" class="pill">Redis: &mdash;</span>
              <span id="monUptimeBadge" class="pill">Uptime: &mdash;</span>
            </div>
          </div>
          <div class="row">
            <label class="row" style="margin:0;font-size:0.8rem;cursor:pointer">
              <input id="monAutoRefresh" type="checkbox" checked style="width:auto"> Auto (5s)
            </label>
            <button class="btn secondary sm" onclick="loadMonitoring()">Refresh</button>
            <a class="btn secondary sm" href="/metrics" target="_blank" style="text-decoration:none">Raw /metrics</a>
            <button class="btn sm" onclick="downloadMonitoringJSON()">Export JSON</button>
          </div>
        </div>
      </div>

      <div class="stats">
        <div class="stat"><div class="stat-label">Total HTTP Requests</div><div id="mTotalReq" class="stat-val">0</div></div>
        <div class="stat"><div class="stat-label">Total gRPC Calls</div><div id="mGRPCTotal" class="stat-val">0</div></div>
        <div class="stat"><div class="stat-label">P95 Latency</div><div id="mP95" class="stat-val">0 ms</div></div>
        <div class="stat"><div class="stat-label">In-Flight</div><div id="mInFlight" class="stat-val">0</div></div>
        <div class="stat"><div class="stat-label">Rate Limited (429)</div><div id="mRate429" class="stat-val">0</div></div>
        <div class="stat"><div class="stat-label">Goroutines</div><div id="mGoroutines" class="stat-val">0</div></div>
        <div class="stat"><div class="stat-label">Heap Memory</div><div id="mHeap" class="stat-val">0 MB</div></div>
      </div>

      <div class="grid">
        <div class="card">
          <h3>Request Throughput Trend (Live)</h3>
          <svg id="monSparkline" viewBox="0 0 420 110" style="width:100%;height:120px;background:rgba(4,7,15,0.65);border:1px solid var(--border);border-radius:12px"></svg>
          <p id="monAvgNote" style="color:var(--muted);font-size:0.78rem;margin:0.5rem 0 0">Collecting samples every 5 seconds...</p>
        </div>

        <div class="card">
          <h3>Latency Distribution (Histogram)</h3>
          <div id="monLatencyBars"></div>
        </div>
      </div>

      <div class="card">
        <h3>Traffic Breakdown by Route &amp; Status</h3>
        <div style="overflow:auto">
          <table>
            <thead><tr><th>Method</th><th>Route</th><th>Status</th><th>Requests</th><th style="width:30%">Share</th></tr></thead>
            <tbody id="monRoutesTable"></tbody>
          </table>
        </div>
      </div>

      <div class="card">
        <div class="row" style="justify-content:space-between;margin-bottom:0.5rem">
          <h3 style="margin:0">gRPC RPC Telemetry (<code>/api.Aegis/*</code>)</h3>
          <span id="monGRPCAvgBadge" class="pill">Avg gRPC latency: 0 ms</span>
        </div>
        <div style="overflow:auto">
          <table>
            <thead><tr><th>RPC Method</th><th>gRPC Status</th><th>Calls</th><th style="width:30%">Share</th></tr></thead>
            <tbody id="monGRPCTable"></tbody>
          </table>
        </div>
      </div>
    </section>
  </div>
</main>

<script>
const ISSUER = {{.IssuerURL}} || window.location.origin;
let adminToken = sessionStorage.getItem("aegis_console_token") || "";
let currentDev = null;
let isSuperAdmin = false;
let activeOrgID = "";
let pgTokens = JSON.parse(sessionStorage.getItem("aegis_pg_tokens") || "null");
let monTimer = null;
let monLastTotal = null;
let monHistory = [];
let monLastSnapshot = null;

function toast(msg, isErr) {
  const el = document.getElementById("toast");
  if (!el) return;
  el.textContent = msg;
  el.className = "msg " + (isErr ? "err" : "ok");
  setTimeout(() => { el.className = "msg"; }, 4800);
}

// Global error boundary: catch unexpected runtime/promise exceptions without crashing the UI.
window.addEventListener("error", (ev) => {
  toast("Runtime error: " + (ev.message || "unexpected exception"), true);
});
window.addEventListener("unhandledrejection", (ev) => {
  const reason = ev.reason && ev.reason.message ? ev.reason.message : String(ev.reason || "unhandled promise rejection");
  toast("Request error: " + reason, true);
});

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
  const wrap = document.getElementById("providerButtons");
  try {
    const res = await fetch("/console/providers");
    if (!res.ok) throw new Error("HTTP " + res.status);
    const data = await res.json();
    const list = data.providers || [];
    if (!list.length) {
      wrap.innerHTML = '<p style="color:var(--muted);font-size:0.84rem">No OAuth providers configured yet. Sign in with Admin Token below to add Google or GitHub.</p>';
      return;
    }
    wrap.innerHTML = list.map(p =>
      '<button class="btn" style="width:100%;margin-bottom:0.6rem;display:flex;justify-content:space-between;align-items:center" onclick="startConsoleOAuthLogin(\'' + esc(p.id) + '\')">' +
      '<span>Continue with ' + esc(p.name) + '</span><span>&rarr;</span></button>'
    ).join("");
  } catch (e) {
    if (wrap) {
      wrap.innerHTML = '<p style="color:#b91c1c;font-size:0.84rem">Failed to load login providers: ' + esc(e.message) + '</p>';
    }
    toast("Failed to load providers: " + e.message, true);
  }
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
    isSuperAdmin = !!me.is_super_admin;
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

function openDocsView() {
  if (document.getElementById("workspace").style.display === "none") {
    enterWorkspace(false);
  }
  switchTab("docs");
}

function lockConsole() {
  adminToken = "";
  currentDev = null;
  isSuperAdmin = false;
  if (monTimer) { clearInterval(monTimer); monTimer = null; }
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
  const monTabBtn = document.getElementById("tabBtnMonitoring");
  if (monTabBtn) monTabBtn.style.display = (unlocked && isSuperAdmin) ? "inline-block" : "none";
  renderEndpoints();
  if (unlocked) {
    loadOrgs();
    loadClients();
    loadConnectors();
    loadUsers();
    loadSessions();
    if (isSuperAdmin) loadMonitoring();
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
  if (name === "docs") {
    renderDocSnippet();
    renderMcpConfig();
    loadDocMarkdown("ai");
  }
  if (name === "monitoring" && isSuperAdmin) {
    loadMonitoring();
    if (!monTimer) {
      monTimer = setInterval(() => {
        const auto = document.getElementById("monAutoRefresh");
        if (auto && auto.checked && document.getElementById("tab-monitoring").classList.contains("active")) {
          loadMonitoring();
        }
      }, 5000);
    }
  }
}

async function loadMonitoring() {
  if (!isSuperAdmin) return;
  try {
    const data = await api("/monitoring");
    monLastSnapshot = data;
    const m = data.metrics || {};

    document.getElementById("monStorageBadge").textContent = "Storage: " + (data.storage_type || "memory");
    const rBadge = document.getElementById("monRedisBadge");
    rBadge.className = data.redis_healthy ? "pill live" : "pill";
    rBadge.textContent = "Revocation (" + (data.revocation_type || "memory") + "): " + (data.redis_healthy ? "Healthy" : "Degraded");
    document.getElementById("monUptimeBadge").textContent = "Uptime: " + formatUptime(m.uptime_seconds || 0);

    document.getElementById("mTotalReq").textContent = m.total_requests || 0;
    document.getElementById("mGRPCTotal").textContent = m.grpc_total || 0;
    document.getElementById("mP95").textContent = (m.p95_latency_ms || 0).toFixed(1) + " ms";
    document.getElementById("mInFlight").textContent = m.in_flight || 0;
    document.getElementById("mRate429").textContent = m.rate_limited_429 || 0;
    document.getElementById("mGoroutines").textContent = m.goroutines || 0;
    document.getElementById("mHeap").textContent = (m.heap_alloc_mb || 0).toFixed(2) + " MB";

    const curTotal = m.total_requests || 0;
    const delta = monLastTotal === null ? 0 : Math.max(0, curTotal - monLastTotal);
    monLastTotal = curTotal;
    monHistory.push(delta);
    if (monHistory.length > 30) monHistory.shift();
    renderSparkline(monHistory);
    document.getElementById("monAvgNote").textContent =
      "Avg latency: " + (m.avg_latency_ms || 0).toFixed(2) + " ms · GC cycles: " + (m.num_gc || 0) + " · Sys mem: " + (m.sys_mem_mb || 0).toFixed(1) + " MB";

    const buckets = m.latency_buckets || [];
    const maxB = Math.max(1, ...buckets.map(b => b.count));
    document.getElementById("monLatencyBars").innerHTML = buckets.map(b => {
      const pct = Math.round((b.count / maxB) * 100);
      return '<div style="display:flex;align-items:center;gap:0.6rem;margin-bottom:0.42rem;font-size:0.78rem">' +
        '<code style="min-width:64px;color:var(--muted)">' + esc(b.label) + '</code>' +
        '<div style="flex:1;height:9px;background:rgba(255,255,255,0.06);border-radius:999px;overflow:hidden">' +
        '<div style="width:' + pct + '%;height:100%;background:linear-gradient(90deg,#6366f1,#06b6d4);border-radius:999px"></div></div>' +
        '<span style="min-width:36px;text-align:right">' + b.count + '</span></div>';
    }).join("");

    const routes = m.routes || [];
    const totalR = Math.max(1, routes.reduce((acc, r) => acc + r.count, 0));
    document.getElementById("monRoutesTable").innerHTML = routes.map(r => {
      const pct = Math.round((r.count / totalR) * 100);
      const pillCls = r.status === "2xx" ? "pill live" : "pill";
      return '<tr><td><code>' + esc(r.method) + '</code></td><td><code>' + esc(r.path) + '</code></td>' +
        '<td><span class="' + pillCls + '">' + esc(r.status) + '</span></td>' +
        '<td><strong>' + r.count + '</strong></td>' +
        '<td><div style="height:8px;background:rgba(255,255,255,0.06);border-radius:999px;overflow:hidden">' +
        '<div style="width:' + pct + '%;height:100%;background:linear-gradient(90deg,#6366f1,#10b981)"></div></div></td></tr>';
    }).join("") || '<tr><td colspan="5" style="color:var(--muted)">No traffic recorded yet</td></tr>';

    document.getElementById("monGRPCAvgBadge").textContent = "Avg gRPC latency: " + (m.grpc_avg_latency_ms || 0).toFixed(2) + " ms";
    const rpcs = m.grpc_rpcs || [];
    const totalG = Math.max(1, rpcs.reduce((acc, g) => acc + g.count, 0));
    document.getElementById("monGRPCTable").innerHTML = rpcs.map(g => {
      const pct = Math.round((g.count / totalG) * 100);
      const ok = g.code === "0";
      const label = ok ? "0 (OK)" : ("Code " + g.code);
      return '<tr><td><code>' + esc(g.method) + '</code></td>' +
        '<td><span class="' + (ok ? "pill live" : "pill") + '">' + esc(label) + '</span></td>' +
        '<td><strong>' + g.count + '</strong></td>' +
        '<td><div style="height:8px;background:rgba(255,255,255,0.06);border-radius:999px;overflow:hidden">' +
        '<div style="width:' + pct + '%;height:100%;background:linear-gradient(90deg,#06b6d4,#6366f1)"></div></div></td></tr>';
    }).join("") || '<tr><td colspan="4" style="color:var(--muted)">No gRPC calls recorded yet</td></tr>';
  } catch (e) { toast(e.message, true); }
}

function renderSparkline(vals) {
  const svg = document.getElementById("monSparkline");
  if (!svg || !vals.length) return;
  const w = 420, h = 110, pad = 12;
  const maxV = Math.max(1, ...vals);
  const step = vals.length > 1 ? (w - pad * 2) / (vals.length - 1) : 0;
  const pts = vals.map((v, i) => {
    const x = pad + i * step;
    const y = h - pad - ((v / maxV) * (h - pad * 2));
    return x.toFixed(1) + "," + y.toFixed(1);
  }).join(" ");
  const area = pad + "," + (h - pad) + " " + pts + " " + (pad + (vals.length - 1) * step).toFixed(1) + "," + (h - pad);
  svg.innerHTML =
    '<defs><linearGradient id="sg" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#6366f1" stop-opacity="0.45"/><stop offset="100%" stop-color="#06b6d4" stop-opacity="0.02"/></linearGradient></defs>' +
    '<polygon points="' + area + '" fill="url(#sg)"/>' +
    '<polyline points="' + pts + '" fill="none" stroke="#38bdf8" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>';
}

function formatUptime(sec) {
  const s = Math.floor(sec);
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const rem = s % 60;
  return h > 0 ? (h + "h " + m + "m") : (m > 0 ? (m + "m " + rem + "s") : (rem + "s"));
}

function renderMcpConfig() {
  const el = document.getElementById("docMcpJson");
  if (!el) return;
  el.textContent = JSON.stringify({
    mcpServers: {
      "aegis-auth": {
        url: ISSUER + "/mcp",
        headers: {
          Authorization: "Bearer <YOUR_ADMIN_TOKEN>"
        }
      }
    }
  }, null, 2);
}

function renderDocSnippet() {
  const el = document.getElementById("docSnippetCode");
  if (!el) return;
  const fw = document.getElementById("docFramework").value;
  const cid = (document.getElementById("docClientID").value || "my-app").trim();
  const snippets = {
    nextjs: [
      "// Next.js / Auth.js (NextAuth v5) custom OIDC provider",
      "{",
      '  id: "aegis-auth",',
      '  name: "Sign in",',
      '  type: "oidc",',
      '  issuer: "' + ISSUER + '",',
      '  clientId: process.env.AUTH_CLIENT_ID || "' + cid + '",',
      "  clientSecret: process.env.AUTH_CLIENT_SECRET,",
      '  authorization: { params: { scope: "openid email profile groups offline_access" } }',
      "}"
    ].join("\n"),
    express: [
      "// Express middleware calling /webhook/verify (RS256 + Upstash blacklist + RBAC)",
      "function requireAuth(requiredPerm) {",
      "  return async (req, res, next) => {",
      '    const r = await fetch("' + ISSUER + '/webhook/verify", {',
      '      method: "POST",',
      '      headers: { "Content-Type": "application/json" },',
      "      body: JSON.stringify({",
      '        token: (req.headers.authorization || "").replace(/^Bearer\\s+/i, ""),',
      "        required_permission: requiredPerm",
      "      })",
      "    });",
      "    if (!r.ok) return res.status(r.status).json(await r.json());",
      "    req.user = await r.json();",
      "    next();",
      "  };",
      "}"
    ].join("\n"),
    go: [
      "// Go HTTP middleware verifying Bearer JWT via /webhook/verify",
      'req, _ := http.NewRequestWithContext(ctx, "GET", "' + ISSUER + '/webhook/verify?required_permission=orders:read", nil)',
      'req.Header.Set("Authorization", r.Header.Get("Authorization"))',
      "resp, err := http.DefaultClient.Do(req)",
      "if err != nil || resp.StatusCode != 200 {",
      '    http.Error(w, "unauthorized", http.StatusUnauthorized)',
      "    return",
      "}",
      'userID := resp.Header.Get("X-Auth-User-ID")'
    ].join("\n"),
    fastapi: [
      "# Python / FastAPI dependency verifying JWT via /webhook/verify",
      "import httpx",
      "from fastapi import Header, HTTPException",
      "",
      "async def require_auth(authorization: str = Header(...)):",
      "    async with httpx.AsyncClient() as client:",
      "        r = await client.get(",
      '            "' + ISSUER + '/webhook/verify",',
      '            headers={"Authorization": authorization},',
      '            params={"required_permission": "items:read"},',
      "        )",
      "    if r.status_code != 200:",
      '        raise HTTPException(status_code=r.status_code, detail="Unauthorized")',
      "    return r.json()"
    ].join("\n"),
    nginx: [
      "# Nginx auth_request delegation to Aegis Auth",
      "location = /_auth_verify {",
      "    internal;",
      "    proxy_pass " + ISSUER + "/webhook/verify?required_permission=api:read;",
      "    proxy_pass_request_body off;",
      '    proxy_set_header Content-Length "";',
      "    proxy_set_header Authorization $http_authorization;",
      "}",
      "location /api/ {",
      "    auth_request /_auth_verify;",
      "    auth_request_set $auth_user $upstream_http_x_auth_user_id;",
      "    proxy_set_header X-Auth-User-ID $auth_user;",
      "    proxy_pass http://backend_upstream;",
      "}"
    ].join("\n"),
    grpc: [
      "// Microservice gRPC token + RBAC verification (/api.Aegis/VerifyToken)",
      "// Protocol: HTTP/2 + 5-byte gRPC length-prefixed JSON framing (mTLS)",
      "POST /api.Aegis/VerifyToken",
      "Content-Type: application/grpc+json",
      "",
      "{",
      '  "token": "<USER_ACCESS_JWT>",',
      '  "required_permissions": ["orders:write"],',
      '  "required_audience": "' + cid + '"',
      "}"
    ].join("\n")
  };
  el.textContent = snippets[fw] || "";
}

async function loadDocMarkdown(fileKey) {
  const out = document.getElementById("docMarkdownOut");
  if (!out) return;
  out.textContent = "Loading...";
  try {
    const res = await fetch("/console/docs?file=" + encodeURIComponent(fileKey));
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.error || ("HTTP " + res.status));
    out.textContent = data.content || "";
  } catch (e) {
    out.textContent = "Error loading documentation: " + e.message;
    toast("Docs error: " + e.message, true);
  }
}

function downloadMonitoringJSON() {
  if (!monLastSnapshot) return;
  const blob = new Blob([JSON.stringify(monLastSnapshot, null, 2)], { type: "application/json" });
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = "aegis-monitoring-" + Date.now() + ".json";
  a.click();
}

async function loadMonitoring() {
  if (!isSuperAdmin) return;
  try {
    const data = await api("/monitoring");
    monLastSnapshot = data;
    const m = data.metrics || {};

    document.getElementById("monStorageBadge").textContent = "Storage: " + (data.storage_type || "memory");
    const rBadge = document.getElementById("monRedisBadge");
    rBadge.className = data.redis_healthy ? "pill live" : "pill";
    rBadge.textContent = "Revocation (" + (data.revocation_type || "memory") + "): " + (data.redis_healthy ? "Healthy" : "Degraded");
    document.getElementById("monUptimeBadge").textContent = "Uptime: " + formatUptime(m.uptime_seconds || 0);

    document.getElementById("mTotalReq").textContent = m.total_requests || 0;
    document.getElementById("mP95").textContent = (m.p95_latency_ms || 0).toFixed(1) + " ms";
    document.getElementById("mInFlight").textContent = m.in_flight || 0;
    document.getElementById("mRate429").textContent = m.rate_limited_429 || 0;
    document.getElementById("mGoroutines").textContent = m.goroutines || 0;
    document.getElementById("mHeap").textContent = (m.heap_alloc_mb || 0).toFixed(2) + " MB";

    const curTotal = m.total_requests || 0;
    const delta = monLastTotal === null ? 0 : Math.max(0, curTotal - monLastTotal);
    monLastTotal = curTotal;
    monHistory.push(delta);
    if (monHistory.length > 30) monHistory.shift();
    renderSparkline(monHistory);
    document.getElementById("monAvgNote").textContent =
      "Avg latency: " + (m.avg_latency_ms || 0).toFixed(2) + " ms · GC cycles: " + (m.num_gc || 0) + " · Sys mem: " + (m.sys_mem_mb || 0).toFixed(1) + " MB";

    const buckets = m.latency_buckets || [];
    const maxB = Math.max(1, ...buckets.map(b => b.count));
    document.getElementById("monLatencyBars").innerHTML = buckets.map(b => {
      const pct = Math.round((b.count / maxB) * 100);
      return '<div style="display:flex;align-items:center;gap:0.6rem;margin-bottom:0.42rem;font-size:0.78rem">' +
        '<code style="min-width:64px;color:var(--muted)">' + esc(b.label) + '</code>' +
        '<div style="flex:1;height:9px;background:rgba(255,255,255,0.06);border-radius:999px;overflow:hidden">' +
        '<div style="width:' + pct + '%;height:100%;background:linear-gradient(90deg,#6366f1,#06b6d4);border-radius:999px"></div></div>' +
        '<span style="min-width:36px;text-align:right">' + b.count + '</span></div>';
    }).join("");

    const routes = m.routes || [];
    const totalR = Math.max(1, routes.reduce((acc, r) => acc + r.count, 0));
    document.getElementById("monRoutesTable").innerHTML = routes.map(r => {
      const pct = Math.round((r.count / totalR) * 100);
      const pillCls = r.status === "2xx" ? "pill live" : "pill";
      return '<tr><td><code>' + esc(r.method) + '</code></td><td><code>' + esc(r.path) + '</code></td>' +
        '<td><span class="' + pillCls + '">' + esc(r.status) + '</span></td>' +
        '<td><strong>' + r.count + '</strong></td>' +
        '<td><div style="height:8px;background:rgba(255,255,255,0.06);border-radius:999px;overflow:hidden">' +
        '<div style="width:' + pct + '%;height:100%;background:linear-gradient(90deg,#6366f1,#10b981)"></div></div></td></tr>';
    }).join("") || '<tr><td colspan="5" style="color:var(--muted)">No traffic recorded yet</td></tr>';

    document.getElementById("monGRPCAvgBadge").textContent = "Avg gRPC latency: " + (m.grpc_avg_latency_ms || 0).toFixed(2) + " ms";
    const rpcs = m.grpc_rpcs || [];
    const totalG = Math.max(1, rpcs.reduce((acc, g) => acc + g.count, 0));
    document.getElementById("monGRPCTable").innerHTML = rpcs.map(g => {
      const pct = Math.round((g.count / totalG) * 100);
      const ok = g.code === "0";
      const label = ok ? "0 (OK)" : ("Code " + g.code);
      return '<tr><td><code>' + esc(g.method) + '</code></td>' +
        '<td><span class="' + (ok ? "pill live" : "pill") + '">' + esc(label) + '</span></td>' +
        '<td><strong>' + g.count + '</strong></td>' +
        '<td><div style="height:8px;background:rgba(255,255,255,0.06);border-radius:999px;overflow:hidden">' +
        '<div style="width:' + pct + '%;height:100%;background:linear-gradient(90deg,#06b6d4,#6366f1)"></div></div></td></tr>';
    }).join("") || '<tr><td colspan="4" style="color:var(--muted)">No gRPC calls recorded yet</td></tr>';
  } catch (e) { toast(e.message, true); }
}

function renderSparkline(vals) {
  const svg = document.getElementById("monSparkline");
  if (!svg || !vals.length) return;
  const w = 420, h = 110, pad = 12;
  const maxV = Math.max(1, ...vals);
  const step = vals.length > 1 ? (w - pad * 2) / (vals.length - 1) : 0;
  const pts = vals.map((v, i) => {
    const x = pad + i * step;
    const y = h - pad - ((v / maxV) * (h - pad * 2));
    return x.toFixed(1) + "," + y.toFixed(1);
  }).join(" ");
  const area = pad + "," + (h - pad) + " " + pts + " " + (pad + (vals.length - 1) * step).toFixed(1) + "," + (h - pad);
  svg.innerHTML =
    '<defs><linearGradient id="sg" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#6366f1" stop-opacity="0.45"/><stop offset="100%" stop-color="#06b6d4" stop-opacity="0.02"/></linearGradient></defs>' +
    '<polygon points="' + area + '" fill="url(#sg)"/>' +
    '<polyline points="' + pts + '" fill="none" stroke="#38bdf8" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>';
}

function formatUptime(sec) {
  const s = Math.floor(sec);
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const rem = s % 60;
  return h > 0 ? (h + "h " + m + "m") : (m > 0 ? (m + "m " + rem + "s") : (rem + "s"));
}

function renderMcpConfig() {
  const el = document.getElementById("docMcpJson");
  if (!el) return;
  el.textContent = JSON.stringify({
    mcpServers: {
      "aegis-auth": {
        url: ISSUER + "/mcp",
        headers: {
          Authorization: "Bearer <YOUR_ADMIN_TOKEN>"
        }
      }
    }
  }, null, 2);
}

function renderDocSnippet() {
  const el = document.getElementById("docSnippetCode");
  if (!el) return;
  const fw = document.getElementById("docFramework").value;
  const cid = (document.getElementById("docClientID").value || "my-app").trim();
  const snippets = {
    nextjs: [
      "// Next.js / Auth.js (NextAuth v5) custom OIDC provider",
      "{",
      '  id: "aegis-auth",',
      '  name: "Sign in",',
      '  type: "oidc",',
      '  issuer: "' + ISSUER + '",',
      '  clientId: process.env.AUTH_CLIENT_ID || "' + cid + '",',
      "  clientSecret: process.env.AUTH_CLIENT_SECRET,",
      '  authorization: { params: { scope: "openid email profile groups offline_access" } }',
      "}"
    ].join("\n"),
    express: [
      "// Express middleware calling /webhook/verify (RS256 + Upstash blacklist + RBAC)",
      "function requireAuth(requiredPerm) {",
      "  return async (req, res, next) => {",
      '    const r = await fetch("' + ISSUER + '/webhook/verify", {',
      '      method: "POST",',
      '      headers: { "Content-Type": "application/json" },',
      "      body: JSON.stringify({",
      '        token: (req.headers.authorization || "").replace(/^Bearer\\s+/i, ""),',
      "        required_permission: requiredPerm",
      "      })",
      "    });",
      "    if (!r.ok) return res.status(r.status).json(await r.json());",
      "    req.user = await r.json();",
      "    next();",
      "  };",
      "}"
    ].join("\n"),
    go: [
      "// Go HTTP middleware verifying Bearer JWT via /webhook/verify",
      'req, _ := http.NewRequestWithContext(ctx, "GET", "' + ISSUER + '/webhook/verify?required_permission=orders:read", nil)',
      'req.Header.Set("Authorization", r.Header.Get("Authorization"))',
      "resp, err := http.DefaultClient.Do(req)",
      "if err != nil || resp.StatusCode != 200 {",
      '    http.Error(w, "unauthorized", http.StatusUnauthorized)',
      "    return",
      "}",
      'userID := resp.Header.Get("X-Auth-User-ID")'
    ].join("\n"),
    fastapi: [
      "# Python / FastAPI dependency verifying JWT via /webhook/verify",
      "import httpx",
      "from fastapi import Header, HTTPException",
      "",
      "async def require_auth(authorization: str = Header(...)):",
      "    async with httpx.AsyncClient() as client:",
      "        r = await client.get(",
      '            "' + ISSUER + '/webhook/verify",',
      '            headers={"Authorization": authorization},',
      '            params={"required_permission": "items:read"},',
      "        )",
      "    if r.status_code != 200:",
      '        raise HTTPException(status_code=r.status_code, detail="Unauthorized")',
      "    return r.json()"
    ].join("\n"),
    nginx: [
      "# Nginx auth_request delegation to Aegis Auth",
      "location = /_auth_verify {",
      "    internal;",
      "    proxy_pass " + ISSUER + "/webhook/verify?required_permission=api:read;",
      "    proxy_pass_request_body off;",
      '    proxy_set_header Content-Length "";',
      "    proxy_set_header Authorization $http_authorization;",
      "}",
      "location /api/ {",
      "    auth_request /_auth_verify;",
      "    auth_request_set $auth_user $upstream_http_x_auth_user_id;",
      "    proxy_set_header X-Auth-User-ID $auth_user;",
      "    proxy_pass http://backend_upstream;",
      "}"
    ].join("\n"),
    grpc: [
      "// Microservice gRPC token + RBAC verification (/api.Aegis/VerifyToken)",
      "// Protocol: HTTP/2 + 5-byte gRPC length-prefixed JSON framing (mTLS)",
      "POST /api.Aegis/VerifyToken",
      "Content-Type: application/grpc+json",
      "",
      "{",
      '  "token": "<USER_ACCESS_JWT>",',
      '  "required_permissions": ["orders:write"],',
      '  "required_audience": "' + cid + '"',
      "}"
    ].join("\n")
  };
  el.textContent = snippets[fw] || "";
}

async function loadDocMarkdown(fileKey) {
  const out = document.getElementById("docMarkdownOut");
  if (!out) return;
  out.textContent = "Loading...";
  try {
    const res = await fetch("/console/docs?file=" + encodeURIComponent(fileKey));
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.error || ("HTTP " + res.status));
    out.textContent = data.content || "";
  } catch (e) {
    out.textContent = "Error loading documentation: " + e.message;
    toast("Docs error: " + e.message, true);
  }
}

function downloadMonitoringJSON() {
  if (!monLastSnapshot) return;
  const blob = new Blob([JSON.stringify(monLastSnapshot, null, 2)], { type: "application/json" });
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = "aegis-monitoring-" + Date.now() + ".json";
  a.click();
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
      isSuperAdmin = !!me.is_super_admin;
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
      isSuperAdmin = !!me.is_super_admin;
      enterWorkspace(true);
    } catch (e) {
      adminToken = "";
      sessionStorage.removeItem("aegis_console_token");
      toast("Session expired or invalid: " + e.message, true);
    }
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
