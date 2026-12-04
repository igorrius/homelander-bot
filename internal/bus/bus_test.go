package bus_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/bus"
	"github.com/igorrius/homelander-bot/internal/telemetry"
)

type ping struct{ N int }

func (p ping) Subject() string { return "test.ping." + strconv.Itoa(p.N) }

type pong struct{}

func (pong) Subject() string { return "test.pong" }

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func newBus(t *testing.T) (*bus.Bus, *syncBuf) {
	t.Helper()
	out := &syncBuf{}
	b := bus.New(slog.New(slog.NewTextHandler(out, nil)))
	t.Cleanup(func() { b.Close(context.Background()) })
	return b, out
}

// collect subscribes and returns what the subscriber got after the bus closes.
type got struct {
	mu sync.Mutex
	ns []int
}

func (g *got) add(_ context.Context, p ping) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.ns = append(g.ns, p.N)
}

func (g *got) list() []int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]int(nil), g.ns...)
}

func TestEverySubscriberGetsEveryEventInOrder(t *testing.T) {
	b, _ := newBus(t)
	var a, c got
	bus.Subscribe(b, "a", a.add)
	bus.Subscribe(b, "c", c.add)
	for i := range 50 {
		bus.Publish(b, ping{N: i})
	}
	b.Close(context.Background())
	for name, g := range map[string]*got{"a": &a, "c": &c} {
		ns := g.list()
		if len(ns) != 50 {
			t.Fatalf("%s got %d events, want 50", name, len(ns))
		}
		for i, n := range ns {
			if n != i {
				t.Fatalf("%s: event %d is %d: out of order", name, i, n)
			}
		}
	}
}

func TestEventsGoOnlyToSubscribersOfTheirType(t *testing.T) {
	b, _ := newBus(t)
	var a got
	pongs := make(chan pong, 1)
	bus.Subscribe(b, "pings", a.add)
	bus.Subscribe(b, "pongs", func(_ context.Context, p pong) { pongs <- p })
	bus.Publish(b, pong{})
	b.Close(context.Background())
	if len(a.list()) != 0 {
		t.Fatalf("a ping subscriber got %v", a.list())
	}
	if len(pongs) != 1 {
		t.Fatal("the pong subscriber got nothing")
	}
}

func TestSlowSubscriberBlocksNeitherPublisherNorOthers(t *testing.T) {
	b, out := newBus(t)
	release := make(chan struct{})
	bus.Subscribe(b, "slow", func(context.Context, ping) { <-release })
	fast := make(chan int, 200)
	bus.Subscribe(b, "fast", func(_ context.Context, p ping) { fast <- p.N })
	done := make(chan struct{})
	go func() {
		for i := range 200 {
			bus.Publish(b, ping{N: i})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Publish blocked on a slow subscriber")
	}
	for range 64 { // the fast one keeps up; its queue holds 64
		select {
		case <-fast:
		case <-time.After(5 * time.Second):
			t.Fatal("the fast subscriber was held up by the slow one")
		}
	}
	close(release)
	b.Close(context.Background())
	if !strings.Contains(out.String(), "events dropped") || !strings.Contains(out.String(), "subscriber=slow") {
		t.Fatalf("drops of the slow subscriber not logged:\n%s", out)
	}
}

func TestPanicIsLoggedAndDeliveryGoesOn(t *testing.T) {
	b, out := newBus(t)
	var a got
	bus.Subscribe(b, "boom", func(ctx context.Context, p ping) {
		if p.N == 1 {
			panic("boom")
		}
		a.add(ctx, p)
	})
	for i := range 3 {
		bus.Publish(b, ping{N: i})
	}
	b.Close(context.Background())
	if ns := a.list(); len(ns) != 2 || ns[0] != 0 || ns[1] != 2 {
		t.Fatalf("got %v, want [0 2]", ns)
	}
	if !strings.Contains(out.String(), "subscriber panicked") || !strings.Contains(out.String(), "subject=test.ping.1") {
		t.Fatalf("panic not logged:\n%s", out)
	}
}

func TestCloseDeliversQueuedEventsThenCancelsHandlers(t *testing.T) {
	b, _ := newBus(t)
	started := make(chan struct{})
	var once sync.Once
	var a got
	var last context.Context
	bus.Subscribe(b, "a", func(ctx context.Context, p ping) {
		once.Do(func() { close(started) })
		time.Sleep(time.Millisecond)
		last = ctx
		a.add(ctx, p)
	})
	for i := range 10 {
		bus.Publish(b, ping{N: i})
	}
	<-started
	b.Close(context.Background())
	if n := len(a.list()); n != 10 {
		t.Fatalf("got %d events before Close returned, want 10", n)
	}
	if last.Err() == nil {
		t.Fatal("the handlers' context is still live after Close")
	}
	bus.Publish(b, ping{N: 99})
	bus.Subscribe(b, "late", a.add)
	if n := len(a.list()); n != 10 {
		t.Fatalf("an event published after Close was delivered")
	}
}

func TestCloseGivesUpAtTheDeadline(t *testing.T) {
	b, out := newBus(t)
	release := make(chan struct{})
	defer close(release)
	var handlerCtx context.Context
	entered := make(chan struct{})
	bus.Subscribe(b, "stuck", func(ctx context.Context, _ ping) {
		handlerCtx = ctx
		close(entered)
		<-release
	})
	bus.Publish(b, ping{})
	<-entered
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	b.Close(ctx)
	if handlerCtx.Err() == nil {
		t.Fatal("the stuck handler's context was not cancelled")
	}
	if !strings.Contains(out.String(), "closed before subscribers finished") {
		t.Fatalf("not logged:\n%s", out)
	}
}

func TestNilBusDropsPublishes(t *testing.T) {
	bus.Publish[ping](nil, ping{})
}

func TestInstrumentCountsEventsAndQueues(t *testing.T) {
	tel, err := telemetry.New(telemetry.Options{Interval: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tel.Close(context.Background()) }()
	b, _ := newBus(t)
	b.Instrument(tel.Meter("bus"))
	release := make(chan struct{})
	bus.Subscribe(b, "slow", func(context.Context, ping) { <-release })
	for i := range 70 {
		bus.Publish(b, ping{N: i})
	}
	rec := httptest.NewRecorder()
	tel.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	close(release)
	out := rec.Body.String()
	for _, re := range []string{
		`homelander_bus_events_published_total\{event="test.ping"[^}]*\} 70`,
		`homelander_bus_queue_length\{[^}]*subscriber="slow"[^}]*\} (63|64)`,
		`homelander_bus_events_dropped_total\{[^}]*subscriber="slow"[^}]*\} [5-6]`,
	} {
		if !regexp.MustCompile(re).MatchString(out) {
			t.Errorf("metrics lack %s:\n%s", re, grepLines(out, "homelander_bus"))
		}
	}
}

func grepLines(s, sub string) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.Contains(l, sub) {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}
