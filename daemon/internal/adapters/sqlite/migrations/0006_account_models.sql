CREATE TABLE credential_models (
    credential_id TEXT NOT NULL,
    model_id      TEXT NOT NULL,
    source        TEXT NOT NULL CHECK (source IN ('listing','learned')),
    available     INTEGER NOT NULL DEFAULT 1 CHECK (available IN (0,1)),
    observed_at   INTEGER NOT NULL,
    PRIMARY KEY (credential_id, model_id)
) STRICT;

CREATE INDEX idx_credential_models_model ON credential_models(model_id);

CREATE TABLE credential_rosters (
    credential_id TEXT PRIMARY KEY,
    source        TEXT NOT NULL CHECK (source IN ('listing','learned')),
    models_count  INTEGER NOT NULL DEFAULT 0,
    observed_at   INTEGER NOT NULL
) STRICT;
