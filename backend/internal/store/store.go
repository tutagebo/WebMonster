package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"michica/internal/game"
)

type Store struct {
	DB      *sql.DB
	Actions []game.Action
	Limits  game.Limits
}

func Open(dsn string, actions []game.Action, limits game.Limits) (*Store, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	ready := false
	defer func() {
		if !ready {
			db.Close()
		}
	}()
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(3 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	for {
		err = db.PingContext(ctx)
		if err == nil {
			break
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("database unavailable: %w", ctx.Err())
		case <-time.After(time.Second):
		}
	}
	if err = bootstrap(ctx, db, actions, limits); err != nil {
		return nil, err
	}
	ready = true
	return &Store{DB: db, Actions: actions, Limits: limits}, nil
}
