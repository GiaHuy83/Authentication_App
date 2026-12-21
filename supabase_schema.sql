-- Aegis Auth — Clean Hybrid Multi-Tenant Supabase PostgreSQL Schema (9 persistent tables)
-- Ephemeral OIDC sessions & tokens (auth_requests, auth_codes, refresh_tokens, offline_sessions,
-- device_requests, device_tokens, JWT blacklist, global logout cutoff) are managed in Upstash Redis with TTL.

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

-- 4. Per-Organization / Developer Auth Configs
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

-- 5. Tenant-scoped OAuth2 Clients & Per-Service RBAC Permissions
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

-- 8. Tenant-scoped Outbound Webhooks (HMAC-SHA256 signed auth event subscribers)
CREATE TABLE IF NOT EXISTS webhooks (
    id     TEXT PRIMARY KEY,
    org_id TEXT NOT NULL DEFAULT '',
    url    TEXT NOT NULL,
    secret TEXT NOT NULL DEFAULT '',
    events TEXT NOT NULL DEFAULT '["*"]'
);

-- 9. Cryptographic RSA Signing Keys (auto-rotated)
CREATE TABLE IF NOT EXISTS signing_keys (
    id      TEXT PRIMARY KEY,
    payload TEXT NOT NULL
);

-- Standard Audit & Soft-Delete columns on all 9 persistent tables
DO $$
DECLARE
    tbl TEXT;
    tables TEXT[] := ARRAY[
        'developers', 'organizations', 'org_members', 'org_configs',
        'clients', 'passwords', 'connectors', 'webhooks', 'signing_keys'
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
CREATE INDEX IF NOT EXISTS idx_org_members_dev      ON public.org_members(developer_id);

-- Security: Enable RLS on all 9 public tables (blocks public Supabase Data API access)
ALTER TABLE developers    ENABLE ROW LEVEL SECURITY;
ALTER TABLE organizations ENABLE ROW LEVEL SECURITY;
ALTER TABLE org_members   ENABLE ROW LEVEL SECURITY;
ALTER TABLE org_configs   ENABLE ROW LEVEL SECURITY;
ALTER TABLE clients       ENABLE ROW LEVEL SECURITY;
ALTER TABLE passwords     ENABLE ROW LEVEL SECURITY;
ALTER TABLE connectors    ENABLE ROW LEVEL SECURITY;
ALTER TABLE webhooks      ENABLE ROW LEVEL SECURITY;
ALTER TABLE signing_keys  ENABLE ROW LEVEL SECURITY;
