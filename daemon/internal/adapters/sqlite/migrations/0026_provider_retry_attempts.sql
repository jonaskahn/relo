ALTER TABLE providers ADD COLUMN retry_attempts INTEGER;
ALTER TABLE providers DROP COLUMN retry_backoff;
