-- Aegis Auth — Complete Multi-Tenant Supabase PostgreSQL Schema (14 tables)
-- Note: Aegis Auth automatically runs these migrations on startup when DATABASE_URL is set.
-- You can also execute this script directly in Supabase Dashboard -> SQL Editor.

-- 1. Developer accounts (auto-provisioned on Google / GitHub / OIDC login)
CREATE TABLE IF NOT EXISTS developers (
    id               TEXT PRIMARY KEY,
    email            TEXT NOT NULL UNIQUE,
    name             TEXT NOT NULL,
    provider         TEXT NOT NULL,
    provider_user_id TEXT NOT NULL,
    created_at       BIGINT NOT NULL,
    last_login_at    BIGINT NOT NULL
);

-- 2. Organizations (tenants / workspaces isolating each developer's apps & configs)
CREATE TABLE IF NOT EXISTS organizations (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    slug       TEXT NOT NULL UNIQUE,
    owner_id   TEXT NOT NULL REFERENCES developers(id) ON DELETE CASCADE,
    created_at BIGINT NOT NULL
);

-- 3. Organization memberships (RBAC: owner | admin | member)
CREATE TABLE IF NOT EXISTS org_members (
    org_id       TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    developer_id TEXT NOT NULL REFERENCES developers(id) ON DELETE CASCADE,
    email        TEXT NOT NULL,
    name         TEXT NOT NULL,
    role         TEXT NOT NULL,
    joined_at    BIGINT NOT NULL,
    PRIMARY KEY (org_id, developer_id)
);

-- 4. Per-Organization / Developer Auth Configs (branding, token TTLs, approval behavior, CORS)
CREATE TABLE IF NOT EXISTS org_configs (
    org_id                    TEXT PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
    frontend_name             TEXT NOT NULL DEFAULT 'Aegis Auth',
    logo_url                  TEXT NOT NULL DEFAULT '',
    skip_approval_screen      BOOLEAN NOT NULL DEFAULT FALSE,
    id_token_ttl_seconds      BIGINT NOT NULL DEFAULT 86400,
    refresh_token_ttl_seconds BIGINT NOT NULL DEFAULT 2592000,
    allowed_origins           TEXT NOT NULL DEFAULT '[]',
    updated_at                BIGINT NOT NULL
);

-- 5. Tenant-scoped OAuth2 Clients
CREATE TABLE IF NOT EXISTS clients (
    id                  TEXT PRIMARY KEY,
    org_id              TEXT NOT NULL DEFAULT '',
    secret              TEXT NOT NULL,
    redirect_uris       TEXT NOT NULL,
    trusted_peers       TEXT NOT NULL,
    public              BOOLEAN NOT NULL,
    name                TEXT NOT NULL,
    logo_url            TEXT NOT NULL,
    allowed_grant_types TEXT NOT NULL DEFAULT '[]',
    allowed_scopes      TEXT NOT NULL DEFAULT '[]',
    permissions         TEXT NOT NULL DEFAULT '{}'
);

-- 6. Tenant-scoped Local End-Users
CREATE TABLE IF NOT EXISTS passwords (
    email    TEXT PRIMARY KEY,
    org_id   TEXT NOT NULL DEFAULT '',
    hash     TEXT NOT NULL,
    username TEXT NOT NULL,
    user_id  TEXT NOT NULL
);

-- 7. Tenant-scoped Dynamic Upstream IdP Connectors (Google, GitHub, Facebook, OIDC)
CREATE TABLE IF NOT EXISTS connectors (
    id     TEXT PRIMARY KEY,
    org_id TEXT NOT NULL DEFAULT '',
    type   TEXT NOT NULL,
    name   TEXT NOT NULL,
    config TEXT NOT NULL
);

-- 8-14. OIDC Runtime State & Cryptographic Keys
CREATE TABLE IF NOT EXISTS auth_requests (
    id      TEXT PRIMARY KEY,
    payload TEXT NOT NULL,
    expiry  BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS auth_codes (
    id      TEXT PRIMARY KEY,
    payload TEXT NOT NULL,
    expiry  BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS refresh_tokens (
    id      TEXT PRIMARY KEY,
    payload TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS offline_sessions (
    session_key TEXT PRIMARY KEY,
    payload     TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS device_requests (
    user_code TEXT PRIMARY KEY,
    payload   TEXT NOT NULL,
    expiry    BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS device_tokens (
    device_code TEXT PRIMARY KEY,
    payload     TEXT NOT NULL,
    expiry      BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS signing_keys (
    id      TEXT PRIMARY KEY,
    payload TEXT NOT NULL
);

-- Idempotent column upgrades for existing tables
ALTER TABLE clients    ADD COLUMN IF NOT EXISTS org_id TEXT NOT NULL DEFAULT '';
ALTER TABLE passwords  ADD COLUMN IF NOT EXISTS org_id TEXT NOT NULL DEFAULT '';
ALTER TABLE connectors ADD COLUMN IF NOT EXISTS org_id TEXT NOT NULL DEFAULT '';

-- Standard Audit & Soft-Delete columns on all 15 tables
DO $$
DECLARE
    tbl TEXT;
    tables TEXT[] := ARRAY[
        'developers', 'organizations', 'org_members', 'org_configs',
        'clients', 'passwords', 'connectors', 'webhooks',
        'auth_requests', 'auth_codes', 'refresh_tokens', 'offline_sessions',
        'device_requests', 'device_tokens', 'signing_keys'
    ];
BEGIN
    FOREACH tbl IN ARRAY tables LOOP
        EXECUTE format('ALTER TABLE public.%I ADD COLUMN IF NOT EXISTS create_datetime TIMESTAMPTZ NOT NULL DEFAULT NOW()', tbl);
        EXECUTE format('ALTER TABLE public.%I ADD COLUMN IF NOT EXISTS create_by       TEXT        NOT NULL DEFAULT ''system''', tbl);
        EXECUTE format('ALTER TABLE public.%I ADD COLUMN IF NOT EXISTS update_datetime TIMESTAMPTZ NOT NULL DEFAULT NOW()', tbl);
        EXECUTE format('ALTER TABLE public.%I ADD COLUMN IF NOT EXISTS update_by       TEXT        NOT NULL DEFAULT ''system''', tbl);
        EXECUTE format('ALTER TABLE public.%I ADD COLUMN IF NOT EXISTS deleted_flag    BOOLEAN     NOT NULL DEFAULT FALSE', tbl);
        EXECUTE format('ALTER TABLE public.%I ADD COLUMN IF NOT EXISTS delete_datetime TIMESTAMPTZ', tbl);
        EXECUTE format('ALTER TABLE public.%I ADD COLUMN IF NOT EXISTS delete_by       TEXT', tbl);
    END LOOP;
END $$;

-- Partial indexes for fast active-record lookups (deleted_flag = FALSE)
CREATE INDEX IF NOT EXISTS idx_clients_active       ON public.clients(org_id)     WHERE deleted_flag = FALSE;
CREATE INDEX IF NOT EXISTS idx_passwords_active     ON public.passwords(org_id)   WHERE deleted_flag = FALSE;
CREATE INDEX IF NOT EXISTS idx_connectors_active    ON public.connectors(org_id)  WHERE deleted_flag = FALSE;
CREATE INDEX IF NOT EXISTS idx_webhooks_active      ON public.webhooks(org_id)    WHERE deleted_flag = FALSE;
CREATE INDEX IF NOT EXISTS idx_developers_active    ON public.developers(email)   WHERE deleted_flag = FALSE;
CREATE INDEX IF NOT EXISTS idx_organizations_active ON public.organizations(slug) WHERE deleted_flag = FALSE;

-- Indexes for fast tenant-isolated lookups
CREATE INDEX IF NOT EXISTS idx_clients_org       ON clients(org_id);
CREATE INDEX IF NOT EXISTS idx_passwords_org     ON passwords(org_id);
CREATE INDEX IF NOT EXISTS idx_connectors_org    ON connectors(org_id);
CREATE INDEX IF NOT EXISTS idx_org_members_dev   ON org_members(developer_id);
CREATE INDEX IF NOT EXISTS idx_developers_email  ON developers(email);

-- Security: Enable RLS on all public tables (blocks public Supabase Data API anon/authenticated
-- access to signing_keys, passwords, secrets, and tokens; Go backend connects via direct Postgres role).
ALTER TABLE developers       ENABLE ROW LEVEL SECURITY;
ALTER TABLE organizations    ENABLE ROW LEVEL SECURITY;
ALTER TABLE org_members      ENABLE ROW LEVEL SECURITY;
ALTER TABLE org_configs      ENABLE ROW LEVEL SECURITY;
ALTER TABLE clients          ENABLE ROW LEVEL SECURITY;
ALTER TABLE passwords        ENABLE ROW LEVEL SECURITY;
ALTER TABLE connectors       ENABLE ROW LEVEL SECURITY;
ALTER TABLE auth_requests    ENABLE ROW LEVEL SECURITY;
ALTER TABLE auth_codes       ENABLE ROW LEVEL SECURITY;
ALTER TABLE refresh_tokens   ENABLE ROW LEVEL SECURITY;
ALTER TABLE offline_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE device_requests  ENABLE ROW LEVEL SECURITY;
ALTER TABLE device_tokens    ENABLE ROW LEVEL SECURITY;
ALTER TABLE signing_keys     ENABLE ROW LEVEL SECURITY;
ALTER TABLE webhooks         ENABLE ROW LEVEL SECURITY;
