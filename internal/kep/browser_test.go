package kep

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The browser signs with a copy of the engine the server checks with: they must be the same build.
func TestBrowserEngineIsTheServers(t *testing.T) {
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/igorrius/uapki-go").Output()
	if err != nil {
		t.Skip("no go command to find the module: ", err)
	}
	server, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(out)), "uapki.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	browser, err := os.ReadFile("../../web/src/lib/kep/uapki.wasm")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(server, browser) {
		t.Fatal("web/src/lib/kep/uapki.wasm is not uapki-go's: run `make kep-engine` and commit the file")
	}
}
