UPDATE usage_events SET timestamp = timestamp * 1000 WHERE timestamp > 0 AND timestamp < 100000000000;

ALTER TABLE usage_events ADD COLUMN credential_id TEXT;

CREATE INDEX idx_usage_credential ON usage_events(credential_id, timestamp);
