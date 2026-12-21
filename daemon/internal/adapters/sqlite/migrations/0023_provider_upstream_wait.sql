ALTER TABLE providers ADD COLUMN timeout_seconds INTEGER;
ALTER TABLE providers ADD COLUMN retry_backoff TEXT;
