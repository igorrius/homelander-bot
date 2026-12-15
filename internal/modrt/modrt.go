// Package modrt runs a module's JavaScript in QuickJS compiled to WASM, on
// wazero (ADR-0003), and gives it host API v1: the global object
// homelander, whose functions call one Go function (Host) with JSON.
//
// The sandbox is the WASM boundary: an instance mounts an empty directory as
// its file system, has no network, environment or process, and reaches the
// core only through Host. Every call runs under a time limit; an instance
// that ran out of time is dead and must be loaded again. An instance is not
// safe for concurrent use: Call holds a lock, so one module's events run one
// at a time.
package modrt

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fastschema/qjs"
)

// Host serves a module's call of the host API: name is the function
// ("data.get"), args the JSON array of its arguments. It returns the JSON
// result, a *Refusal the module sees as a HomelanderError, or another error,
// which the module sees as code "internal" without its text.
type Host func(ctx context.Context, name string, args json.RawMessage) (json.RawMessage, error)

// Refusal is an error a module is shown: it throws a HomelanderError with
// this code and message in the module.
type Refusal struct {
	Code, Message string
}

func (r *Refusal) Error() string { return r.Code + ": " + r.Message }

// Refuse returns a *Refusal.
func Refuse(code, format string, args ...any) error {
	return &Refusal{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Output gets what the module printed outside the host API (print,
// std.out): level is "info" for stdout and "error" for stderr, one line at a
// time.
type Output func(level, line string)

// Limits are an instance's technical guards. Zero fields take the defaults.
type Limits struct {
	Memory  int           // bytes of QuickJS heap; default 32 MiB
	Stack   int           // bytes of stack; default 512 KiB
	Timeout time.Duration // per Load and per Call; default 2 s
}

// Default limits.
const (
	DefaultMemory  = 32 << 20
	DefaultStack   = 512 << 10
	DefaultTimeout = 2 * time.Second
	// MaxCallSize caps the JSON a module passes to one host call and the
	// event or result of one Call.
	MaxCallSize = 1 << 20
)

func (l Limits) withDefaults() Limits {
	if l.Memory <= 0 {
		l.Memory = DefaultMemory
	}
	if l.Stack <= 0 {
		l.Stack = DefaultStack
	}
	if l.Timeout <= 0 {
		l.Timeout = DefaultTimeout
	}
	return l
}

// Errors of Load and Call.
var (
	// ErrTimeout: the module ran past its time limit; the instance is dead.
	ErrTimeout = errors.New("modrt: the module ran out of time")
	// ErrNoExport: the module does not export the function.
	ErrNoExport = errors.New("modrt: the module does not export this function")
	// ErrDead: the instance timed out or crashed before; load it again.
	ErrDead = errors.New("modrt: the instance is dead")
	// ErrTooLarge: an event or a result is larger than MaxCallSize.
	ErrTooLarge = errors.New("modrt: too large")
)

// JSError is an exception the module threw, or a syntax error in its source.
type JSError struct {
	Message string // the exception and its stack
}

func (e *JSError) Error() string { return e.Message }

//go:embed prelude.js
var prelude string

// Engine loads modules. Instances get no filesystem: QuickJS's std and os
// objects are always there, so the WASM filesystem is mounted at dir, a path
// under an empty directory of the engine that never exists. Opening, writing
// or listing any file fails; nothing a module does reaches the disk, and no
// module leaves files for another.
type Engine struct {
	root string // the engine's empty directory
	dir  string // root/none: mounted, never created
	warm sync.Once
	werr error
}

// New returns an engine. The QuickJS WASM is compiled on the first Load (about
// half a second), not here.
func New() (*Engine, error) {
	dir, err := os.MkdirTemp("", "homelander-modrt-")
	if err != nil {
		return nil, fmt.Errorf("modrt: empty directory: %w", err)
	}
	return &Engine{root: dir, dir: filepath.Join(dir, "none")}, nil
}

// Close removes the engine's directory. Instances must be closed first.
func (e *Engine) Close() error { return os.RemoveAll(e.root) }

// Instance is one loaded module.
type Instance struct {
	mu      sync.Mutex
	rt      *qjs.Runtime
	cancel  context.CancelFunc
	exports *qjs.Value
	host    Host
	limits  Limits
	callCtx context.Context
	// The running call's time limit: host calls do not count against it.
	timer   *time.Timer
	left    time.Duration
	resumed time.Time
	dead    bool
	memory  atomic.Int64 // WASM memory after the last call
}

// Load evaluates source as an ES module named module.js, with host API v1
// installed first. Host calls the module makes while it loads (top-level code)
// get ctx. The module's exports are what Call can call.
func (e *Engine) Load(ctx context.Context, source string, host Host, out Output, l Limits) (inst *Instance, err error) {
	if len(source) > MaxCallSize {
		return nil, ErrTooLarge
	}
	l = l.withDefaults()
	// The first runtime compiles the QuickJS WASM, which may take longer
	// than a module's time limit; it is not the module's time.
	e.warm.Do(func() {
		var rt *qjs.Runtime
		rt, e.werr = qjs.New(qjs.Option{CWD: e.dir, Context: context.Background(), CloseOnContextDone: true})
		if e.werr == nil {
			rt.Close()
		}
	})
	if e.werr != nil {
		return nil, fmt.Errorf("modrt: compile the engine: %w", e.werr)
	}
	if out == nil {
		out = func(string, string) {}
	}
	run, cancel := context.WithCancel(context.Background())
	i := &Instance{cancel: cancel, host: host, limits: l, callCtx: ctx}
	var timedOut atomic.Bool
	// The time limit counts the module's own code: making the runtime and
	// the prelude is the core's time, and slow on a busy machine.
	timer := time.AfterFunc(time.Hour, func() { timedOut.Store(true); cancel() })
	defer timer.Stop()
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("modrt: load: %v", p)
		}
		if err != nil {
			if timedOut.Load() {
				err = ErrTimeout
			}
			i.kill()
			inst = nil
		}
	}()
	i.rt, err = qjs.New(qjs.Option{
		CWD:                e.dir, // never the process's directory: the module would read its files
		Context:            run,
		CloseOnContextDone: true, // the time limit; qjs ignores MaxExecutionTime
		MemoryLimit:        l.Memory,
		MaxStackSize:       l.Stack,
		Stdout:             &lineWriter{level: "info", out: out},
		Stderr:             &lineWriter{level: "error", out: out},
	})
	if err != nil {
		return nil, err
	}
	c := i.rt.Context()
	c.SetFunc("__homelander_v1", i.bridge)
	if err := eval(c, "prelude.js", prelude); err != nil {
		return nil, err
	}
	timer.Reset(l.Timeout)
	if v, err := c.Eval("module.js", qjs.Code(source), qjs.TypeModule()); err != nil {
		return nil, &JSError{Message: err.Error()}
	} else if v != nil {
		v.Free()
	}
	// A second module imports the first by name to reach its exports.
	if v, err := c.Eval("exports.js", qjs.Code(`import * as m from "module.js"; globalThis.__exports = m;`), qjs.TypeModule()); err != nil {
		return nil, &JSError{Message: err.Error()}
	} else if v != nil {
		v.Free()
	}
	g := c.Global()
	i.exports = g.GetPropertyStr("__exports")
	if err := eval(c, "cleanup.js", `delete globalThis.__exports;`); err != nil {
		return nil, err
	}
	return i, nil
}

func eval(c *qjs.Context, name, code string) error {
	v, err := c.Eval(name, qjs.Code(code))
	if err != nil {
		return &JSError{Message: err.Error()}
	}
	if v != nil {
		v.Free()
	}
	return nil
}

// Has reports whether the module exports a function named fn.
func (i *Instance) Has(fn string) (ok bool) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.dead {
		return false
	}
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	f := i.exports.GetPropertyStr(fn)
	defer f.Free()
	return f.IsFunction()
}

// Call calls the module's exported function fn with arg (JSON) and returns
// its result as JSON ("null" for undefined). A returned promise is awaited.
// Host calls made meanwhile get ctx. When ctx ends or the time limit passes,
// the instance is stopped and is dead afterwards. The time limit counts the
// module's own code, not the host calls it makes.
func (i *Instance) Call(ctx context.Context, fn string, arg json.RawMessage) (out json.RawMessage, err error) {
	if len(arg) > MaxCallSize {
		return nil, ErrTooLarge
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.dead {
		return nil, ErrDead
	}
	var timedOut atomic.Bool
	grown := false
	timer := time.AfterFunc(i.limits.Timeout, func() { timedOut.Store(true); i.cancel() })
	i.timer, i.left, i.resumed = timer, i.limits.Timeout, time.Now()
	defer func() { timer.Stop(); i.timer = nil }()
	stop := context.AfterFunc(ctx, i.cancel)
	defer stop()
	i.callCtx = ctx
	defer func() { i.callCtx = context.Background() }()
	defer func() {
		p := recover()
		switch {
		case timedOut.Load():
			out, err = nil, ErrTimeout
		case ctx.Err() != nil:
			out, err = nil, ctx.Err()
		case p != nil:
			out, err = nil, fmt.Errorf("modrt: %s: %v", fn, p)
		case grown:
		default:
			return
		}
		i.dead = true
		i.kill()
	}()
	c := i.rt.Context()
	f := i.exports.GetPropertyStr(fn)
	defer f.Free()
	if !f.IsFunction() {
		return nil, ErrNoExport
	}
	if len(arg) == 0 {
		arg = json.RawMessage("null")
	}
	a := parseJSON(c, string(arg))
	defer a.Free()
	this := c.NewUndefined()
	res, err := c.Invoke(f, this, a)
	if err != nil {
		return nil, &JSError{Message: err.Error()}
	}
	if res.IsPromise() {
		res, err = res.Await() // Await consumes the promise
		if err != nil {
			return nil, &JSError{Message: err.Error()}
		}
	}
	defer res.Free()
	if res.IsUndefined() {
		return json.RawMessage("null"), nil
	}
	s, err := stringify(i.rt, res)
	if err != nil {
		return nil, &JSError{Message: err.Error()}
	}
	if len(s) > MaxCallSize {
		return nil, ErrTooLarge
	}
	if s == "" || s == "undefined" {
		s = "null"
	}
	// QuickJS does not count every allocation against Memory (arrays slip
	// through), so an instance whose WASM memory grew past four times the
	// limit is dropped after the call and loaded afresh for the next one.
	size := int64(i.rt.Mem().Size())
	i.memory.Store(size)
	grown = size > 4*int64(i.limits.Memory)
	return json.RawMessage(s), nil
}

// stringify returns JSON.stringify(v), "undefined" when it gives no string.
// It does not use qjs's Value.JSONStringify: that frees the C string before
// Go reads it, so the next allocation can overwrite its first bytes and a
// result of some lengths comes back garbled.
func stringify(rt *qjs.Runtime, v *qjs.Value) (string, error) {
	c := rt.Context()
	j := c.Global().GetPropertyStr("JSON")
	defer j.Free()
	fn := j.GetPropertyStr("stringify")
	defer fn.Free()
	out, err := c.Invoke(fn, j, v)
	if err != nil {
		return "", err
	}
	defer out.Free()
	if !out.IsString() {
		return "undefined", nil
	}
	return goString(rt, out), nil
}

// goString stands in for qjs's Value.String, which frees only the pointer
// to the C string and never the string itself (JS_FreeCString): a copy of
// every string read from the module stayed in its WASM memory.
func goString(rt *qjs.Runtime, v *qjs.Value) string {
	c := rt.Context()
	p := c.Call("QJS_ToCString", c.Raw(), v.Raw()).Raw()
	if p == 0 {
		return ""
	}
	defer c.FreeHandle(p)
	m := rt.Mem()
	addr, size := m.UnpackPtr(p)
	if addr == 0 {
		return ""
	}
	defer c.Call("JS_FreeCString", c.Raw(), uint64(addr))
	b, err := m.Read(addr, uint64(size))
	if err != nil {
		panic(err)
	}
	return string(b)
}

// MemoryBytes is the size of the instance's WASM memory (0 when dead). It
// never waits for a call in progress: then it gives the size after the last one.
func (i *Instance) MemoryBytes() int64 {
	if !i.mu.TryLock() {
		return i.memory.Load()
	}
	defer i.mu.Unlock()
	if i.dead || i.rt == nil {
		return 0
	}
	defer func() { _ = recover() }()
	n := int64(i.rt.Mem().Size())
	i.memory.Store(n)
	return n
}

// Dead reports whether the instance must be loaded again.
func (i *Instance) Dead() bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.dead
}

// Close frees the instance.
func (i *Instance) Close() {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.dead = true
	i.kill()
}

// kill closes the runtime; qjs panics on a runtime its context stopped.
func (i *Instance) kill() {
	defer func() { _ = recover() }()
	i.cancel()
	if i.rt != nil {
		rt := i.rt
		i.rt, i.exports = nil, nil
		rt.Close()
	}
}

// bridge is __homelander_v1(name, argsJSON): it returns {"ok": result} or
// {"error": {"code", "message"}} as JSON, which the prelude unwraps.
func (i *Instance) bridge(this *qjs.This) (v *qjs.Value, err error) {
	c := this.Context()
	defer func() {
		if p := recover(); p != nil {
			v, err = newString(c, refusalJSON("internal", "the host failed")), nil
		}
	}()
	args := this.Args()
	defer func() { // qjs hands the arguments over as copies and never frees them
		for _, a := range args {
			a.Free()
		}
	}()
	if len(args) != 2 {
		return newString(c, refusalJSON("invalid", "bad host call")), nil
	}
	name, raw := goString(i.rt, args[0]), goString(i.rt, args[1])
	if len(raw) > MaxCallSize {
		return newString(c, refusalJSON("too_large", "the arguments are larger than 1 MiB")), nil
	}
	// The host's time (a database, a request to a site) is not the
	// module's: the time limit stops while the host works.
	if t := i.timer; t != nil && t.Stop() {
		i.left -= time.Since(i.resumed)
		defer func() {
			i.resumed = time.Now()
			t.Reset(max(i.left, time.Millisecond))
		}()
	}
	res, herr := i.host(i.callCtx, name, json.RawMessage(raw))
	if herr != nil {
		var r *Refusal
		if errors.As(herr, &r) {
			return newString(c, refusalJSON(r.Code, r.Message)), nil
		}
		return newString(c, refusalJSON("internal", "the host failed")), nil
	}
	if len(res) == 0 {
		res = json.RawMessage("null")
	}
	return newString(c, `{"ok":`+string(res)+`}`), nil
}

// newString and parseJSON stand in for qjs's Context.NewString and
// ParseJSON, which copy the Go string into the WASM heap and never free the
// copy (ParseJSON "frees" it as a JS value, which does nothing): every event
// and every host call leaked its JSON there, and the instance's memory only
// grew (K7's telemetry module, 2026-12-15).
func newString(c *qjs.Context, s string) *qjs.Value {
	h := c.NewStringHandle(s)
	defer c.FreeHandle(h.Raw())
	return c.Call("QJS_NewString", c.Raw(), h.Raw())
}

func parseJSON(c *qjs.Context, s string) *qjs.Value {
	h := c.NewStringHandle(s)
	defer c.FreeHandle(h.Raw())
	return c.Call("QJS_ParseJSON", c.Raw(), h.Raw())
}

func refusalJSON(code, msg string) string {
	b, _ := json.Marshal(map[string]any{"error": map[string]string{"code": code, "message": msg}})
	return string(b)
}

// lineWriter hands what a module prints to Output line by line, each cut to
// 2000 bytes, keeping at most one unfinished line.
type lineWriter struct {
	level string
	out   Output
	buf   strings.Builder
}

const maxLine = 2000

func (w *lineWriter) Write(p []byte) (int, error) {
	for _, b := range p {
		if b == '\n' {
			w.flush()
			continue
		}
		if w.buf.Len() < maxLine {
			w.buf.WriteByte(b)
		}
	}
	return len(p), nil
}

func (w *lineWriter) flush() {
	w.out(w.level, w.buf.String())
	w.buf.Reset()
}
