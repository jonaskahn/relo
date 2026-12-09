// Account ordering commits the order and connection strategy as one change.
package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/jonaskahn/relo/internal/account"
)

// SaveAccountOrder rejects stale account sets and saves manual routing atomically.
func (s *CredentialStore) SaveAccountOrder(ctx context.Context, providerID string, ids []string) error {
	tx, err := s.repo.db.sql.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin account order: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := saveAccountPositions(ctx, tx, providerID, ids); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, "UPDATE providers SET pool_strategy = ?, updated_at = ? WHERE id = ?",
		account.StrategyManualOrder, nowMs(), providerID)
	if err != nil {
		return fmt.Errorf("save manual routing: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("save manual routing: %w", err)
	}
	if count != 1 {
		return account.ErrInvalidOrder
	}
	return tx.Commit()
}

func saveAccountPositions(ctx context.Context, tx *sql.Tx, providerID string, ids []string) error {
	var count int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM credentials WHERE provider_id = ? AND deleted_at IS NULL", providerID).Scan(&count); err != nil {
		return fmt.Errorf("read accounts for ordering: %w", err)
	}
	if len(ids) == 0 || len(ids) != count {
		return account.ErrInvalidOrder
	}
	seen := make(map[string]bool, len(ids))
	for index, id := range ids {
		if seen[id] {
			return account.ErrInvalidOrder
		}
		seen[id] = true
		result, err := tx.ExecContext(ctx, "UPDATE credentials SET order_position = ?, updated_at = ? WHERE id = ? AND provider_id = ? AND deleted_at IS NULL",
			index+1, time.Now().Unix(), id, providerID)
		if err != nil {
			return fmt.Errorf("save account position: %w", err)
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("save account position: %w", err)
		}
		if affected != 1 {
			return account.ErrInvalidOrder
		}
	}
	return nil
}
