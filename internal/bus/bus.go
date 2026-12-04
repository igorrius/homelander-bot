// Package bus is the core's in-process event bus, built on go-vein: typed
// events, fan-out to every subscriber, and a publisher that never blocks.
//
// Each subscriber gets the events of its type one at a time, in the order
// they were published, on its own goroutine, so a slow subscriber holds up
// neither the publisher nor the others. Its queue holds 64 events; when it is
// full, new events for that subscriber are dropped and logged. Nothing
// survives a restart: what must not be lost (delivery to modules) goes
// through a durable queue fed by a subscriber.
//
// Events name themselves with a subject in NATS style (dot-separated tokens,
// such as group.message.telegram.-1001234), so another transport can carry
// them later without renaming anything.
package bus

import (
	"context"
	"log/slog"
	"sync"

	vein "github.com/igorrius/go-vein"
)

// Event is anything published on the bus.
type Event interface {
	// Subject is the event's name in NATS style: dot-separated tokens
	// without spaces, '*' or '>'.
	Subject() string
}

// Bus delivers events to subscribers. Create it with New; a nil *Bus drops
// what is published to it.
type Bus struct {
	d   vein.Dispatcher
	log *slog.Logger

	// run is the context handlers run in; it ends after Close has drained
	// the queues (or given up waiting).
	run    context.Context
	cancel context.CancelFunc
	stop   chan struct{}
	wg     sync.WaitGroup

	mu     sync.Mutex
	closed bool
}

// New returns an empty bus.
func New(log *slog.Logger) *Bus {
	run, cancel := context.WithCancel(context.Background())
	return &Bus{log: log, run: run, cancel: cancel, stop: make(chan struct{})}
}

// Publish hands e to every subscriber of its type and returns at once.
func Publish[T Event](b *Bus, e T) {
	if b == nil {
		return
	}
	vein.PublishTo(&b.d, e)
}

// Subscribe calls handle for every event of type T published after it
// returns, one at a time and in order. name identifies the subscriber in
// logs. A panic in handle is logged and the next event is delivered.
// Subscribing to a closed bus does nothing.
func Subscribe[T Event](b *Bus, name string, handle func(context.Context, T)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		b.log.Warn("bus: subscribe after close", "subscriber", name)
		return
	}
	sub := vein.SubscribeTo[T](&b.d)
	ch := sub.OnC()
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		w := worker[T]{b: b, name: name, sub: sub, handle: handle}
		for {
			select {
			case e := <-ch:
				w.deliver(e)
			case <-b.stop:
				sub.Unsubscribe()
				for { // what was queued before Close is still delivered
					select {
					case e := <-ch:
						w.deliver(e)
					default:
						return
					}
				}
			}
		}
	}()
}

type worker[T Event] struct {
	b       *Bus
	name    string
	sub     vein.Subscription[T]
	handle  func(context.Context, T)
	dropped uint64
}

func (w *worker[T]) deliver(e T) {
	if n := w.sub.DroppedEvents(); n > w.dropped {
		w.b.log.Warn("bus: events dropped, subscriber too slow", "subscriber", w.name, "count", n-w.dropped)
		w.dropped = n
	}
	defer func() {
		if p := recover(); p != nil {
			w.b.log.Error("bus: subscriber panicked", "subscriber", w.name, "subject", e.Subject(), "panic", p)
		}
	}()
	w.handle(w.b.run, e)
}

// Close stops delivery: every subscriber finishes the events already queued
// for it, until ctx is done; then the context handlers run in is cancelled.
// Events published after Close are dropped.
func (b *Bus) Close(ctx context.Context) {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}
	b.closed = true
	close(b.stop)
	b.mu.Unlock()
	done := make(chan struct{})
	go func() { b.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
		b.log.Warn("bus: closed before subscribers finished", "err", ctx.Err())
	}
	b.cancel()
}
