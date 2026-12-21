ALTER TABLE access_keys ADD COLUMN owner TEXT NOT NULL DEFAULT '';

CREATE INDEX idx_access_keys_owner ON access_keys(owner) WHERE owner <> '';

CREATE TABLE integrations (
    id         TEXT PRIMARY KEY,
    enabled    INTEGER NOT NULL DEFAULT 0 CHECK (enabled IN (0,1)),
    key_id     TEXT NOT NULL DEFAULT '',
    state      TEXT NOT NULL DEFAULT 'off' CHECK (state IN ('off','on','drifted','error')),
    last_error TEXT NOT NULL DEFAULT '',
    updated_at INTEGER NOT NULL
) STRICT;

CREATE TABLE integration_files (
    integration_id TEXT NOT NULL REFERENCES integrations(id) ON DELETE CASCADE,
    kind           TEXT NOT NULL,
    path           TEXT NOT NULL DEFAULT '',
    digest         TEXT NOT NULL DEFAULT '',
    snapshot_path  TEXT NOT NULL DEFAULT '',
    updated_at     INTEGER NOT NULL,
    PRIMARY KEY (integration_id, kind)
) STRICT;

CREATE TABLE integration_ops (
    id             TEXT PRIMARY KEY,
    integration_id TEXT NOT NULL,
    action         TEXT NOT NULL,
    detail         TEXT NOT NULL DEFAULT '{}',
    created_at     INTEGER NOT NULL
) STRICT;

CREATE INDEX idx_integration_ops ON integration_ops(integration_id, created_at);
