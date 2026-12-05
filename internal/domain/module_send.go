package domain

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/igorrius/homelander-bot/internal/modrt"
)

// Guards and timings of http.send, a module's outgoing webhook.
const (
	moduleSendPerRun   = 10
	moduleSendMaxQueue = 1000
	moduleSendBatch    = 20
	moduleSendAnswer   = 4 << 10 // how much of a failed answer the log keeps
)

// moduleSendBackoff are the waits before each retry: five attempts in all
// over about two and a half hours.
var moduleSendBackoff = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour}

// Headers of a request http.send makes.
const (
	ModuleSendDelivery  = "X-Homelander-Delivery"
	ModuleSendTimestamp = "X-Homelander-Timestamp"
	// ModuleSendSignature is "sha256=" and the hex HMAC-SHA256, keyed with
	// the secret setting, of the timestamp, a dot and the body.
	ModuleSendSignature = "X-Homelander-Signature"
)

// ModuleSendSign returns the signature of a request http.send makes: what
// a receiver compares with the ModuleSendSignature header.
func ModuleSendSign(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// moduleSendReq is what a module asks http.send for: a fetch request and
// the secret setting that signs it.
type moduleSendReq struct {
	moduleFetchReq
	Sign string `json:"sign"`
}

// httpSend queues a request to a host the manifest lists. It leaves only
// when the run commits, and is retried when the other side fails; the
// module does not wait for it. In shadow mode it is logged, not sent.
func (run *moduleRun) httpSend(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	var req moduleSendReq
	if err := arg(args, 0, &req); err != nil {
		return nil, err
	}
	if req.Method == "" {
		req.Method = http.MethodPost
	}
	req.Method = strings.ToUpper(req.Method)
	if !slices.Contains(moduleFetchMethods, req.Method) || req.Method == http.MethodHead {
		return nil, modrt.Refuse("invalid", "method %s is not one of POST, PUT, PATCH, DELETE, GET", req.Method)
	}
	u, err := allowedURL(run.mod.Manifest, req.URL)
	if err != nil {
		return nil, err
	}
	body, ctype, err := req.body()
	if err != nil {
		return nil, err
	}
	if len(body) > moduleFetchMaxSend {
		return nil, modrt.Refuse("too_large", "a request body is at most %d KiB", moduleFetchMaxSend>>10)
	}
	if req.Sign != "" && !run.mod.Manifest.Settings.isSecret(req.Sign) {
		return nil, modrt.Refuse("invalid", "sign names %q, which is not a secret setting of the manifest", req.Sign)
	}
	if run.sends >= moduleSendPerRun {
		return nil, modrt.Refuse("limit", "at most %d requests to send per event", moduleSendPerRun)
	}
	headers := map[string]string{}
	for k, v := range req.Headers {
		if moduleHeaderAllowed(k) {
			headers[http.CanonicalHeaderKey(k)] = v
		}
	}
	if ctype != "" && headers["Content-Type"] == "" {
		headers["Content-Type"] = ctype
	}
	run.sends++
	if run.test != nil {
		return ok(map[string]any{"queued": true, "test": true})
	}
	if run.mod.Shadow {
		run.add("info", fmt.Sprintf("shadow mode: would send %s %s", req.Method, u.Redacted()),
			map[string]any{"method": req.Method, "url": u.Redacted(), "bytes": len(body)})
		return ok(map[string]any{"queued": false, "shadow": true})
	}
	n, err := run.rt.R.InstalledModules.SendCount(ctx, run.mod.Code)
	if err != nil {
		return nil, err
	}
	if n >= moduleSendMaxQueue {
		return nil, modrt.Refuse("limit", "%d requests are already waiting to go", n)
	}
	now := run.rt.Now()
	s := ModuleSend{Module: run.mod.Code, RunID: run.id, Method: req.Method, URL: u.String(), Headers: headers, Body: body,
		Sign: req.Sign, NextAt: now, CreatedAt: now}
	if err := run.rt.R.InstalledModules.SendEnqueue(ctx, &s); err != nil {
		return nil, err
	}
	return ok(map[string]any{"queued": true, "id": s.ID})
}

// moduleHeaderAllowed drops the headers a module may not set.
func moduleHeaderAllowed(k string) bool {
	switch strings.ToLower(k) {
	case "host", "connection", "content-length", "transfer-encoding", "proxy-authorization", "cookie":
		return false
	}
	return !strings.HasPrefix(strings.ToLower(k), "x-homelander-")
}

func (s ModuleSettingsSchema) isSecret(key string) bool {
	for _, f := range s.Fields {
		if f.Key == key {
			return f.Type == SettingSecret
		}
	}
	return false
}

// secretValue returns the saved value of a secret setting ("" when unset).
func (m InstalledModule) secretValue(key string) string {
	norm, err := m.Manifest.Settings.Normalize(m.Settings)
	if err != nil {
		return ""
	}
	var s map[string]json.RawMessage
	_ = json.Unmarshal(norm, &s)
	var v string
	_ = json.Unmarshal(s[key], &v)
	return v
}

func (r *ModuleRuntime) sendWakeCh() chan struct{} {
	r.sendOnce.Do(func() { r.sendWake = make(chan struct{}, 1) })
	return r.sendWake
}

// wakeSends asks the sender to look for requests now; it never blocks.
func (r *ModuleRuntime) wakeSends() {
	select {
	case r.sendWakeCh() <- struct{}{}:
	default:
	}
}

// runSends delivers modules' outgoing requests until ctx ends, apart from
// the events so a slow receiver does not hold the modules up.
func (r *ModuleRuntime) runSends(ctx context.Context, tick time.Duration) {
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		for {
			n, err := r.SendOnce(ctx)
			if err != nil && ctx.Err() == nil {
				r.Log.Warn("module sends failed", "err", err)
			}
			if n < moduleSendBatch || ctx.Err() != nil {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-r.sendWakeCh():
		}
	}
}

// SendOnce delivers the requests that are due and returns how many.
func (r *ModuleRuntime) SendOnce(ctx context.Context) (int, error) {
	due, err := r.R.InstalledModules.SendDue(ctx, r.Now(), moduleSendBatch)
	if err != nil {
		return 0, err
	}
	for _, s := range due {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		if err := r.deliverSend(ctx, s); err != nil {
			return 0, err
		}
	}
	return len(due), nil
}

// errSendPermanent marks a failure a retry will not fix.
type errSendPermanent struct{ msg string }

func (e errSendPermanent) Error() string { return e.msg }

// deliverSend makes one attempt and records how it went.
func (r *ModuleRuntime) deliverSend(ctx context.Context, s ModuleSend) error {
	mod, err := r.R.InstalledModules.Get(ctx, s.Module)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return r.R.InstalledModules.SendDone(ctx, s.ID)
		}
		return err
	}
	run := &moduleRun{rt: r, mod: mod, id: s.RunID}
	status, answer, sendErr := r.sendHTTP(ctx, mod, s)
	attempt := s.Attempts + 1
	attrs := map[string]any{"method": s.Method, "url": s.URL, "attempt": attempt, "delivery": s.ID}
	if status > 0 {
		attrs["status"] = status
	}
	var perm errSendPermanent
	result := "sent"
	switch {
	case sendErr == nil:
		run.add("info", fmt.Sprintf("sent %s %s: %d", s.Method, s.URL, status), attrs)
		err = r.R.InstalledModules.SendDone(ctx, s.ID)
	case errors.As(sendErr, &perm) || attempt > len(moduleSendBackoff):
		result = "failed"
		if answer != "" {
			attrs["answer"] = answer
		}
		run.add("error", fmt.Sprintf("gave up sending %s %s after %d attempts: %s", s.Method, s.URL, attempt, sendErr), attrs)
		err = r.R.InstalledModules.SendDone(ctx, s.ID)
	default:
		result = "retry"
		next := moduleSendBackoff[attempt-1]
		run.add("warn", fmt.Sprintf("sending %s %s failed, next try in %s: %s", s.Method, s.URL, next, sendErr), attrs)
		err = r.R.InstalledModules.SendRetry(ctx, s.ID, attempt, r.Now().Add(next), sendErr.Error())
	}
	if lerr := r.R.InstalledModules.AddLog(ctx, run.logs); lerr != nil {
		r.Log.Warn("writing a module log failed", "module", mod.Code, "err", lerr)
	}
	r.m.send(ctx, mod.Code, result)
	return ignoreNotFound(err)
}

// sendHTTP makes the request: to a host the manifest still lists, signed
// when it asks to be. A 2xx answer is success; 408, 425, 429 and 5xx, and
// network failures, are worth a retry; any other answer is not.
func (r *ModuleRuntime) sendHTTP(ctx context.Context, mod InstalledModule, s ModuleSend) (int, string, error) {
	u, err := allowedURL(mod.Manifest, s.URL)
	if err != nil {
		return 0, "", errSendPermanent{msg: refusalText(err)}
	}
	cctx, cancel := context.WithTimeout(ctx, moduleFetchTimeout)
	defer cancel()
	hr, err := http.NewRequestWithContext(cctx, s.Method, u.String(), bytes.NewReader(s.Body))
	if err != nil {
		return 0, "", errSendPermanent{msg: "bad request"}
	}
	for k, v := range s.Headers {
		hr.Header.Set(k, v)
	}
	hr.Header.Set("User-Agent", "Homelander-module/"+mod.Code)
	hr.Header.Set(ModuleSendDelivery, strconv.FormatInt(s.ID, 10))
	if s.Sign != "" {
		secret := mod.secretValue(s.Sign)
		if secret == "" {
			return 0, "", errSendPermanent{msg: fmt.Sprintf("the secret setting %s that signs it is empty", s.Sign)}
		}
		ts := strconv.FormatInt(r.Now().Unix(), 10)
		hr.Header.Set(ModuleSendTimestamp, ts)
		hr.Header.Set(ModuleSendSignature, ModuleSendSign(secret, ts, s.Body))
	}
	c := *r.httpClient()
	m := mod.Manifest
	c.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) >= moduleFetchRedirect {
			return errors.New("too many redirects")
		}
		_, err := allowedURL(m, next.URL.String())
		return err
	}
	resp, err := c.Do(hr)
	if err != nil {
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			return 0, "", fmt.Errorf("%s did not answer in %s", u.Hostname(), moduleFetchTimeout)
		case errors.Is(err, errPrivateAddress):
			return 0, "", errSendPermanent{msg: u.Hostname() + " is not a public address"}
		}
		var rf *modrt.Refusal
		if errors.As(err, &rf) {
			return 0, "", errSendPermanent{msg: rf.Message}
		}
		return 0, "", errors.New(shortNetErr(err))
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, moduleSendAnswer))
	switch st := resp.StatusCode; {
	case st >= 200 && st < 300:
		return st, "", nil
	case st == http.StatusRequestTimeout || st == http.StatusTooEarly || st == http.StatusTooManyRequests || st >= 500:
		return st, string(data), fmt.Errorf("%s answered %d", u.Hostname(), st)
	default:
		return st, string(data), errSendPermanent{msg: fmt.Sprintf("%s answered %d", u.Hostname(), st)}
	}
}

func refusalText(err error) string {
	var rf *modrt.Refusal
	if errors.As(err, &rf) {
		return rf.Message
	}
	return err.Error()
}

func (mi *moduleInstruments) send(ctx context.Context, module, result string) {
	if mi == nil {
		return
	}
	mi.sends.Add(ctx, 1, metric.WithAttributes(attribute.String("module", module), attribute.String("result", result)))
}
