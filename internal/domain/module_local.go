package domain

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Local network addresses: devices in the building (Home Assistant, a
// controller) that modules may call. An admin lists them; a module calls one
// only when its manifest lists it too. Even then the server itself
// (loopback) and link-local addresses (where clouds keep their metadata)
// stay closed.
const (
	ActModuleLocalNetwork = "module.local_network"
	moduleLocalMax        = 50
)

// ModuleLocalNetwork is what an admin allows modules to reach inside the
// building's network: "host" or "host:port", where host is a name or an IP.
type ModuleLocalNetwork struct {
	Hosts []string `json:"hosts"`
}

// splitHostPort reads "host", "host:port", "[v6]" or "[v6]:port".
func splitHostPort(s string) (host, port string, ok bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" || strings.ContainsAny(s, "/?#@ ") {
		return "", "", false
	}
	if h, p, err := net.SplitHostPort(s); err == nil {
		host, port = h, p
	} else {
		host = strings.TrimSuffix(strings.TrimPrefix(s, "["), "]")
		if strings.Count(host, ":") == 1 { // "host:" or a bad port
			return "", "", false
		}
	}
	if port != "" {
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return "", "", false
		}
	}
	if a, err := netip.ParseAddr(host); err == nil {
		return a.String(), port, localAddr(a)
	}
	if !moduleLocalNameRe.MatchString(host) || len(host) > 253 {
		return "", "", false
	}
	return host, port, true
}

// NormalizeLocalHost checks and normalizes an entry of the local network
// list or of a manifest's http list that has a port or an IP.
func NormalizeLocalHost(s string) (string, bool) {
	h, p, ok := splitHostPort(s)
	if !ok {
		return "", false
	}
	if strings.Contains(h, ":") {
		h = "[" + h + "]"
	}
	if p != "" {
		return h + ":" + p, true
	}
	return h, true
}

// localAddr is an address a module may reach inside the building: private
// (or carrier-grade NAT, IPv6 unique local), never loopback or link-local.
func localAddr(a netip.Addr) bool {
	a = a.Unmap()
	if a.IsLoopback() || a.IsLinkLocalUnicast() || a.IsUnspecified() || a.IsMulticast() || !a.IsValid() {
		return false
	}
	return a.IsPrivate() || netip.MustParsePrefix("100.64.0.0/10").Contains(a)
}

// matchLocal reports whether host:port of a URL with this scheme is an
// entry of list; an entry without a port matches the scheme's default.
func matchLocal(list []string, host, port, scheme string) bool {
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[scheme]
	}
	if a, err := netip.ParseAddr(host); err == nil {
		host = a.String()
	}
	for _, e := range list {
		h, p, ok := splitHostPort(e)
		if !ok || h != host {
			continue
		}
		if p == port || (p == "" && (port == "80" && scheme == "http" || port == "443" && scheme == "https")) {
			return true
		}
	}
	return false
}

// LocalNetwork returns the addresses an admin allowed.
func (r *ModuleRuntime) LocalNetwork(ctx context.Context) (ModuleLocalNetwork, error) {
	n, err := r.R.InstalledModules.LocalNetworkGet(ctx)
	if n.Hosts == nil {
		n.Hosts = []string{}
	}
	return n, err
}

// SaveLocalNetwork checks and keeps the addresses modules may reach in the
// building's network.
func (r *ModuleRuntime) SaveLocalNetwork(ctx context.Context, n ModuleLocalNetwork, a Actor) (ModuleLocalNetwork, error) {
	v := &ValidationError{Fields: map[string]string{}}
	out := ModuleLocalNetwork{Hosts: []string{}}
	if len(n.Hosts) > moduleLocalMax {
		v.Fields["hosts"] = "too_many"
	}
	for i, h := range n.Hosts {
		norm, ok := NormalizeLocalHost(h)
		switch {
		case !ok:
			v.Fields["hosts."+strconv.Itoa(i)] = "invalid"
		case !slices.Contains(out.Hosts, norm):
			out.Hosts = append(out.Hosts, norm)
		}
	}
	if len(v.Fields) > 0 {
		return ModuleLocalNetwork{}, v
	}
	err := r.R.Tx.InTx(ctx, func(ctx context.Context) error {
		prev, err := r.R.InstalledModules.LocalNetworkGet(ctx)
		if err != nil {
			return err
		}
		if err := r.R.InstalledModules.LocalNetworkSave(ctx, out, r.Now()); err != nil {
			return err
		}
		return r.audit(ctx, a, ActModuleLocalNetwork, "", map[string]any{"hosts": out.Hosts, "before": prev.Hosts})
	})
	return out, err
}

// moduleLocalClient is the client of requests to the local network: direct,
// and refusing every address that is not local, after DNS too.
func moduleLocalClient() *http.Client {
	d := &net.Dialer{Timeout: 5 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil || !localAddr(ap.Addr()) {
			return errNotLocal
		}
		return nil
	}}
	return &http.Client{Transport: &http.Transport{Proxy: nil, DialContext: d.DialContext,
		TLSHandshakeTimeout: 5 * time.Second, MaxIdleConns: 20, IdleConnTimeout: 90 * time.Second}}
}

func (r *ModuleRuntime) localClient() *http.Client {
	r.localOnce.Do(func() {
		if r.LocalHTTP == nil {
			r.LocalHTTP = moduleLocalClient()
		}
	})
	return r.LocalHTTP
}
