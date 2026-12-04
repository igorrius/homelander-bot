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

type hooksKey struct{}

type commitHooks struct{ fns []func() }

// WithCommitHooks is for TxRunner implementations: it returns the ctx to run
// a new outermost transaction in and run, which calls the functions given to
// AfterCommit in that ctx, in order. Call run only after a commit.
func WithCommitHooks(ctx context.Context) (context.Context, func()) {
	h := &commitHooks{}
	return context.WithValue(ctx, hooksKey{}, h), func() {
		for _, fn := range h.fns {
			fn()
		}
	}
}

// AfterCommit runs fn once the transaction in ctx has committed, and never
// when it rolls back. Outside a transaction it runs fn at once. Use it for
// what others must not see before the change is saved, such as events.
func AfterCommit(ctx context.Context, fn func()) {
	if h, ok := ctx.Value(hooksKey{}).(*commitHooks); ok {
		h.fns = append(h.fns, fn)
		return
	}
	fn()
}
