package domain

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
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
		"::ffff:127.0.0.1": false} {
		if got := publicAddr(netip.MustParseAddr(addr)); got != public {
			t.Errorf("%s public = %v", addr, got)
		}
	}
}
