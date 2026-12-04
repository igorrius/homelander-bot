// Package sqlite implements storage on SQLite through the pure-Go
// modernc.org/sqlite driver (no CGO).
package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/igorrius/homelander-bot/internal/obs"
	"github.com/igorrius/homelander-bot/internal/storage"

	_ "modernc.org/sqlite" // registers the "sqlite" driver
)

// Open opens (creating if needed) the database file at path, with WAL,
// foreign keys and a busy timeout. The parent directory is created.
func Open(ctx context.Context, path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, fmt.Errorf("create database directory: %w", err)
	}
	q := url.Values{}
	for _, p := range []string{"journal_mode(WAL)", "foreign_keys(1)", "busy_timeout(5000)", "synchronous(NORMAL)"} {
		q.Add("_pragma", p)
	}
	db, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	// One connection: SQLite has a single writer anyway, and pragmas set in
	// the DSN then hold for every statement.
	db.SetMaxOpenConns(1)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("open database %s: %w", path, err)
	}
	return db, nil
}

// Querier is what repositories run statements on: a transaction or the database.
type Querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// DB wraps the database and implements storage.TxRunner.
type DB struct {
	*sql.DB
	// Metrics records transactions; nil records nothing (see Instrument).
	Metrics *Metrics
}

// Metrics are the database's instruments.
type Metrics struct {
	tx metric.Float64Histogram
}

// Instrument makes the database's instruments from m: how long
// transactions take, and how long statements waited for the one connection.
func Instrument(db *sql.DB, m metric.Meter) *Metrics {
	m = obs.Meter(m)
	out := &Metrics{tx: obs.Must(m.Float64Histogram("homelander.db.transaction.duration", metric.WithUnit("s"),
		metric.WithDescription("Time from the start of a transaction to its commit or rollback."), obs.Seconds))}
	wait := obs.Must(m.Float64ObservableCounter("homelander.db.connection.wait", metric.WithUnit("s"),
		metric.WithDescription("Total time statements waited for the database connection (there is one).")))
	waits := obs.Must(m.Int64ObservableCounter("homelander.db.connection.waits",
		metric.WithDescription("How many times a statement had to wait for the database connection.")))
	_, _ = m.RegisterCallback(func(_ context.Context, o metric.Observer) error {
		st := db.Stats()
		o.ObserveFloat64(wait, st.WaitDuration.Seconds())
		o.ObserveInt64(waits, st.WaitCount)
		return nil
	}, wait, waits)
	return out
}

var (
	resultCommit   = metric.WithAttributes(attribute.String("result", "commit"))
	resultRollback = metric.WithAttributes(attribute.String("result", "rollback"))
)

func (m *Metrics) record(start time.Time, committed bool) {
	if m == nil {
		return
	}
	opt := resultRollback
	if committed {
		opt = resultCommit
	}
	m.tx.Record(context.Background(), time.Since(start).Seconds(), opt)
}

var _ storage.TxRunner = DB{}

type txKey struct{}

// InTx runs fn in a transaction stored in ctx. A nested call joins the outer
// transaction. Functions given to storage.AfterCommit run after the outermost
// commit.
func (d DB) InTx(ctx context.Context, fn func(ctx context.Context) error) (err error) {
	if _, ok := ctx.Value(txKey{}).(*sql.Tx); ok {
		return fn(ctx)
	}
	start := time.Now()
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	ctx, committed := storage.WithCommitHooks(ctx)
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			d.Metrics.record(start, false)
			panic(p)
		}
	}()
	if err := fn(context.WithValue(ctx, txKey{}, tx)); err != nil {
		_ = tx.Rollback()
		d.Metrics.record(start, false)
		return err
	}
	if err := tx.Commit(); err != nil {
		d.Metrics.record(start, false)
		return fmt.Errorf("commit transaction: %w", err)
	}
	d.Metrics.record(start, true)
	committed()
	return nil
}

// Q returns the transaction stored in ctx by InTx, else the database.
func (d DB) Q(ctx context.Context) Querier {
	if tx, ok := ctx.Value(txKey{}).(*sql.Tx); ok {
		return tx
	}
	return d.DB
}
