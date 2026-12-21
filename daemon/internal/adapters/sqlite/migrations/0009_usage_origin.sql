ALTER TABLE usage_events ADD COLUMN origin TEXT NOT NULL DEFAULT 'external';

CREATE INDEX idx_usage_origin ON usage_events(origin, timestamp);
