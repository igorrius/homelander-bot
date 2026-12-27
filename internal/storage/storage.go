// Package storage holds the interfaces the domain uses to reach persistent
// storage. Implementations live in subpackages (sqlite today).
package storage

import "context"

// TxRunner runs fn in one transaction; an error from fn rolls it back.
// Repositories called with the ctx passed to fn take part in the transaction.
// An implementation runs the functions given to AfterCommit once the
// outermost transaction has committed (see WithCommitHooks).
type TxRunner interface {
	InTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// DryRunner runs fn in a transaction that is always rolled back, also inside an outer transaction (whose own
// writes stay): to tell what a change would do by doing it. What fn gives to AfterCommit never runs.
type DryRunner interface {
	DryRun(ctx context.Context, fn func(ctx context.Context) error) error
}

// Nester runs fn in a part of the transaction in ctx that an error from fn undoes on its own: what the transaction
// did before stays, and so does the transaction. What fn gives to AfterCommit runs only if fn went well and the
// outermost transaction commits. Outside a transaction it is InTx.
type Nester interface {
	Nested(ctx context.Context, fn func(ctx context.Context) error) error
}

type hooksKey struct{}

type commitHooks struct {
	fns []func(context.Context)
	// outside is the ctx the outermost transaction was started from: no
	// transaction in it, no hooks.
	outside context.Context
}

// WithCommitHooks is for TxRunner implementations: it returns the ctx to run
// a new outermost transaction in and run, which calls the functions given to
// AfterCommit in that ctx, in order. Call run only after a commit.
func WithCommitHooks(ctx context.Context) (context.Context, func()) {
	h := &commitHooks{outside: ctx}
	return context.WithValue(ctx, hooksKey{}, h), func() {
		for _, fn := range h.fns {
			fn(h.outside)
		}
	}
}

// NestCommitHooks is for Nester implementations: it returns the ctx to run a nested part in and keep, which hands the
// functions the part gave to AfterCommit to the transaction around it. Call keep only when the part stays.
func NestCommitHooks(ctx context.Context) (context.Context, func()) {
	outer, _ := ctx.Value(hooksKey{}).(*commitHooks)
	if outer == nil {
		return ctx, func() {}
	}
	h := &commitHooks{outside: outer.outside}
	return context.WithValue(ctx, hooksKey{}, h), func() { outer.fns = append(outer.fns, h.fns...) }
}

// AfterCommit runs fn once the transaction in ctx has committed, and never
// when it rolls back. Outside a transaction it runs fn at once. Use it for
// what others must not see before the change is saved, such as events.
func AfterCommit(ctx context.Context, fn func()) {
	AfterCommitCtx(ctx, func(context.Context) { fn() })
}

// AfterCommitCtx is AfterCommit for a function that reads or writes storage:
// it gets a ctx outside the committed transaction (the ctx the transaction
// was started from), never the transaction's own ctx, which is spent.
func AfterCommitCtx(ctx context.Context, fn func(ctx context.Context)) {
	if h, ok := ctx.Value(hooksKey{}).(*commitHooks); ok {
		h.fns = append(h.fns, fn)
		return
	}
	fn(ctx)
}
