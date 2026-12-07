package domain

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

// TestModuleHTTPClientRefusesPrivateAddresses: the default client of
// http.fetch connects to public addresses only, whatever a name resolves to.
func TestModuleHTTPClientRefusesPrivateAddresses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "inside") }))
	defer srv.Close()
	_, err := moduleHTTPClient().Get(srv.URL)
	if !errors.Is(err, errPrivateAddress) {
		t.Fatalf("loopback = %v", err)
	}
	for addr, public := range map[string]bool{"8.8.8.8": true, "2a00:1450:4001::1": true, "10.1.2.3": false, "192.168.0.1": false,
		"172.16.5.5": false, "100.64.1.1": false, "169.254.169.254": false, "::1": false, "fd00::1": false, "0.0.0.0": false,
		"::ffff:127.0.0.1": false, "0.1.2.3": false, "192.0.0.170": false, "198.18.0.1": false, "240.0.0.1": false,
		"64:ff9b::a9fe:a9fe": false, "64:ff9b::7f00:1": false, "2002:a9fe:a9fe::1": false, "2001:0:4136:e378::1": false,
		"::169.254.169.254": false, "2001:db8::1": false, "1.1.1.1": true, "2606:4700:4700::1111": true} {
		if got := publicAddr(netip.MustParseAddr(addr)); got != public {
			t.Errorf("%s public = %v", addr, got)
		}
	}
}

// TestModuleLocalNetwork: a local address is reachable only when both the
// manifest and the admin's list name it, and never the server itself or a
// link-local address.
func TestModuleLocalNetwork(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "inside") }))
	defer srv.Close()
	if _, err := moduleLocalClient().Get(srv.URL); !errors.Is(err, errNotLocal) {
		t.Fatalf("loopback through the local client = %v", err)
	}
	for addr, local := range map[string]bool{"10.1.2.3": true, "192.168.0.1": true, "172.16.5.5": true, "100.64.1.1": true, "fd00::1": true,
		"8.8.8.8": false, "169.254.169.254": false, "127.0.0.1": false, "::1": false, "fe80::1": false, "0.0.0.0": false,
		"::ffff:127.0.0.1": false, "::ffff:192.168.1.2": true} {
		if got := localAddr(netip.MustParseAddr(addr)); got != local {
			t.Errorf("%s local = %v", addr, got)
		}
	}
	for in, want := range map[string]string{"192.168.1.20:8123": "192.168.1.20:8123", " HomeAssistant.local:8123 ": "homeassistant.local:8123",
		"ha": "ha", "[fd00::1]:80": "[fd00::1]:80", "10.0.0.5": "10.0.0.5", "127.0.0.1": "", "169.254.169.254": "", "8.8.8.8:80": "",
		"ha:0": "", "ha:99999": "", "http://ha": "", "ha/x": "", "": "", "user@ha": ""} {
		got, ok := NormalizeLocalHost(in)
		if !ok {
			got = ""
		}
		if got != want {
			t.Errorf("NormalizeLocalHost(%q) = %q, want %q", in, got, want)
		}
	}
	m := ModuleManifest{HTTP: []string{"api.example.org", "192.168.1.20:8123", "ha.local", "10.0.0.9:8080"}}
	admin := []string{"192.168.1.20:8123", "ha.local", "api.example.org:8443"}
	for raw, want := range map[string]string{
		"https://api.example.org/x":      "public",
		"http://api.example.org/x":       "invalid",
		"https://api.example.org:8443/x": "forbidden", // the admin's list does not open an internet host
		"http://192.168.1.20:8123/api":   "local",
		"https://192.168.1.20:8123/api":  "local",
		"http://192.168.1.20/api":        "invalid", // port 80 is not listed
		"http://ha.local/x":              "local",
		"https://ha.local/x":             "local",
		"http://ha.local:81/x":           "invalid",
		"http://10.0.0.9:8080/":          "invalid", // the manifest's, not the admin's
		"https://10.0.0.9:8080/":         "forbidden",
		"http://192.168.1.21:8123/":      "invalid",
	} {
		_, local, err := allowedURL(m, admin, raw)
		got := "public"
		var rf interface{ Error() string }
		switch {
		case err != nil:
			rf = err
			got = rf.Error()[:strings.Index(rf.Error(), ":")]
		case local:
			got = "local"
		}
		if got != want {
			t.Errorf("%s = %s (%v), want %s", raw, got, err, want)
		}
	}
}
