CREATE TABLE account_model_facts (
    credential_id  TEXT NOT NULL,
    provider_id    TEXT NOT NULL,
    model_id       TEXT NOT NULL,
    context_window INTEGER,
    updated_at     INTEGER NOT NULL,
    PRIMARY KEY (credential_id, provider_id, model_id)
) STRICT;

CREATE INDEX idx_account_model_facts_model ON account_model_facts(provider_id, model_id);
