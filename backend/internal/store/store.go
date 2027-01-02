package store

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type DB struct {
	pool *pgxpool.Pool
	// tx is set on the DB that InTx hands to its callback: every store method
	// called on it then runs inside that one transaction.
	tx            pgx.Tx
	settingsReady atomic.Bool
}

// querier is what store methods run their SQL on: the pool, or the
// transaction of an InTx callback. Begin on a transaction opens a savepoint,
// so methods that use their own transaction still nest inside InTx.
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Begin(ctx context.Context) (pgx.Tx, error)
}

func (db *DB) conn() querier {
	if db.tx != nil {
		return db.tx
	}
	return db.pool
}

// InTx runs fn in one transaction and commits only when fn returns nil; any
// error rolls every change back. The DB passed to fn must not be used after
// fn returns.
func (db *DB) InTx(ctx context.Context, fn func(tx *DB) error) error {
	tx, err := db.conn().Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(&DB{pool: db.pool, tx: tx}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type WaitOptions struct {
	Retries               int
	RetryDelaySeconds     float64
	ConnectTimeoutSeconds int
}

func OpenPool(ctx context.Context, databaseURL string, poolSize int) (*DB, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, err
	}
	if poolSize > 0 {
		cfg.MaxConns = int32(poolSize)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &DB{pool: pool}, nil
}

func (db *DB) Pool() *pgxpool.Pool {
	if db == nil {
		return nil
	}
	return db.pool
}

func (db *DB) Close() {
	if db != nil && db.pool != nil {
		db.pool.Close()
	}
}

func WaitForDatabase(ctx context.Context, databaseURL string, opts WaitOptions, logger *slog.Logger) error {
	retries := opts.Retries
	if retries < 1 {
		retries = 1
	}
	delay := time.Duration(opts.RetryDelaySeconds * float64(time.Second))
	if delay < 0 {
		delay = 0
	}
	timeout := time.Duration(opts.ConnectTimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 5 * time.Second
	}

	var lastErr error
	for attempt := 1; attempt <= retries; attempt++ {
		checkCtx, cancel := context.WithTimeout(ctx, timeout)
		pool, err := OpenPool(checkCtx, databaseURL, 1)
		if err == nil {
			err = pool.Pool().Ping(checkCtx)
			pool.Close()
		}
		cancel()
		if err == nil {
			logger.Info("database is reachable", "database_url", RedactDatabaseURL(databaseURL))
			return nil
		}
		lastErr = err
		if attempt < retries {
			logger.Warn("database is unavailable at startup", "attempt", attempt, "retries", retries, "error", err)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
			}
		}
	}
	if lastErr == nil {
		lastErr = errors.New("database unavailable")
	}
	return fmt.Errorf("database is unreachable after %d attempt(s): %w", retries, lastErr)
}

func RedactDatabaseURL(databaseURL string) string {
	at := strings.LastIndex(databaseURL, "@")
	scheme := strings.Index(databaseURL, "://")
	colon := strings.LastIndex(databaseURL[:max(at, 0)], ":")
	if at <= 0 || scheme < 0 || colon <= scheme+2 {
		return databaseURL
	}
	return databaseURL[:colon+1] + "***" + databaseURL[at:]
}

func max(a int, b int) int {
	if a > b {
		return a
	}
	return b
}
