-- Aegis Auth — Supabase PostgreSQL Schema
-- Note: Aegis Auth automatically runs these migrations on startup when DATABASE_URL is set.
-- You can also run this file directly in Supabase Dashboard -> SQL Editor to inspect/pre-create tables.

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

-- 2. Organizations (workspaces / tenants)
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

CREATE INDEX IF NOT EXISTS idx_org_members_developer ON org_members(developer_id);
CREATE INDEX IF NOT EXISTS idx_developers_email ON developers(email);
