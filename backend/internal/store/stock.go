package store

import (
	"context"
	"database/sql"
	"fmt"
	"michica/internal/game"
	"strings"
)

// Called under the bootstrap advisory lock. NULL is an interrupted-migration marker.
func migrateStock(ctx context.Context, conn *sql.Conn, limits game.Limits) error {
	rows, err := conn.QueryContext(ctx, "SELECT column_name,is_nullable FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='participation'")
	if err != nil {
		return err
	}
	columns := map[string]string{}
	for rows.Next() {
		var name, nullable string
		if err = rows.Scan(&name, &nullable); err != nil {
			rows.Close()
			return err
		}
		columns[name] = nullable
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if _, exists := columns["stock_count"]; !exists {
		if _, err = conn.ExecContext(ctx, "ALTER TABLE participation ADD COLUMN stock_count INT NULL DEFAULT NULL, ADD COLUMN refill_at DATETIME(6) NULL"); err != nil {
			return err
		}
		columns["stock_count"] = "YES"
	}
	if columns["stock_count"] == "YES" {
		if _, legacy := columns["used_count"]; legacy {
			// Preserve the displayed remainder and start recovery from the last care;
			// the date is deliberately ignored, so midnight cannot refill the stock.
			_, err = conn.ExecContext(ctx, "UPDATE participation SET stock_count=LEAST(?,GREATEST(0,?-used_count)),refill_at=CASE WHEN used_count>0 THEN TIMESTAMPADD(MICROSECOND,?,COALESCE(last_care,UTC_TIMESTAMP(6))) ELSE NULL END WHERE stock_count IS NULL", limits.Capacity, limits.Capacity, limits.Recovery.Microseconds())
		} else {
			_, err = conn.ExecContext(ctx, "UPDATE participation SET stock_count=? WHERE stock_count IS NULL", limits.Capacity)
		}
		if err != nil {
			return err
		}
		if _, err = conn.ExecContext(ctx, "ALTER TABLE participation MODIFY COLUMN stock_count INT NOT NULL DEFAULT 4"); err != nil {
			return err
		}
	}
	var drops []string
	// Column names are fixed code constants, never request data.
	for _, name := range []string{"care_day", "used_count", "last_care", "initial_remaining"} {
		if _, exists := columns[name]; exists {
			drops = append(drops, "DROP COLUMN "+name)
		}
	}
	if len(drops) > 0 {
		if _, err = conn.ExecContext(ctx, "ALTER TABLE participation "+strings.Join(drops, ",")); err != nil {
			return fmt.Errorf("stock migration: %w", err)
		}
	}
	return nil
}
