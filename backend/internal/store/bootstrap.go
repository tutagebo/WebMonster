package store

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"michica/internal/game"
)

//go:embed schema.sql
var schema string

// bootstrap serializes schema upgrades and seed synchronization across API replicas.
// Every migration called here must be safe to resume after interrupted MySQL DDL.
func bootstrap(ctx context.Context, db *sql.DB, actions []game.Action, limits game.Limits) error {
	// A database advisory lock serializes bootstrap across API replicas.
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var locked int
	if err = conn.QueryRowContext(ctx, "SELECT GET_LOCK('michica_schema_v1',30)").Scan(&locked); err != nil || locked != 1 {
		return fmt.Errorf("schema lock unavailable")
	}
	defer conn.ExecContext(context.Background(), "SELECT RELEASE_LOCK('michica_schema_v1')")
	for _, q := range strings.Split(schema, ";") {
		if strings.TrimSpace(q) != "" {
			if _, err = conn.ExecContext(ctx, q); err != nil {
				return fmt.Errorf("schema: %w", err)
			}
		}
	}
	if err = migrateStock(ctx, conn, limits); err != nil {
		return err
	}
	for _, a := range actions {
		b, _ := json.Marshal(a)
		if _, err = conn.ExecContext(ctx, "INSERT INTO action_definitions(id,definition,updated_at) VALUES(?,?,UTC_TIMESTAMP(6)) ON DUPLICATE KEY UPDATE definition=VALUES(definition),updated_at=VALUES(updated_at)", a.ID, b); err != nil {
			return err
		}
	}
	state, _ := json.Marshal(game.New(time.Now().UTC()))
	_, err = conn.ExecContext(ctx, "INSERT IGNORE INTO rooms(id,name,creature_name,description,official,state,created_at) VALUES('observatory','はじまりの研究室','まだ名もないきみ','ここは、誰でも参加できる小さな研究室。どんな姿になるかは、みんなのお世話次第。',TRUE,?,UTC_TIMESTAMP(6))", state)
	return err
}
