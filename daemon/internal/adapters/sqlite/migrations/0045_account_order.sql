-- Replace only the constrained strategy column, preserving parent/child rows.
ALTER TABLE providers RENAME COLUMN pool_strategy TO previous_pool_strategy;
ALTER TABLE providers ADD COLUMN pool_strategy TEXT NOT NULL DEFAULT 'least-loaded'
    CHECK (pool_strategy IN ('round-robin','least-loaded','random','manual-order'));
UPDATE providers SET pool_strategy = previous_pool_strategy;
ALTER TABLE providers DROP COLUMN previous_pool_strategy;

ALTER TABLE credentials ADD COLUMN order_position INTEGER CHECK (order_position > 0);
