DELETE FROM quota_snapshots
WHERE credential_id NOT IN (SELECT id FROM credentials WHERE deleted_at IS NULL);

DELETE FROM quota_history
WHERE credential_id NOT IN (SELECT id FROM credentials WHERE deleted_at IS NULL);
