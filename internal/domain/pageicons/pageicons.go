// Package pageicons holds the icons module pages may use: the outline set of Tabler Icons (MIT), name → SVG nodes, so
// a page carries the drawing of each icon it names and the browser loads nothing else. The data is made by
// web/scripts/gen-tabler-icons.mjs.
package pageicons

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"io"
	"sync"
)

//go:embed tabler-outline.json.gz
var packed []byte

var (
	once  sync.Once
	icons map[string]json.RawMessage
)

// aliases are the short names module pages used before the whole set was open; they stay valid.
var aliases = map[string]string{
	"vote": "checkbox", "file": "file-text", "chart": "chart-bar", "check": "check", "alert": "alert-triangle",
	"info": "info-circle", "money": "coin", "map": "map", "message": "message", "tool": "tool", "box": "box",
}

func load() {
	icons = map[string]json.RawMessage{}
	zr, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return
	}
	raw, err := io.ReadAll(zr)
	if err != nil {
		return
	}
	var all struct {
		Icons map[string]json.RawMessage `json:"icons"`
	}
	if json.Unmarshal(raw, &all) == nil && all.Icons != nil {
		icons = all.Icons
	}
}

// Name is the set's own name of an icon (an alias resolved), or "" when there is no such icon.
func Name(name string) string {
	once.Do(load)
	if a, ok := aliases[name]; ok {
		name = a
	}
	if _, ok := icons[name]; ok {
		return name
	}
	return ""
}

// Nodes are the SVG nodes of an icon ([[tag, attrs], …], drawn in a 24×24 box with stroke currentColor), or nil.
func Nodes(name string) json.RawMessage {
	if n := Name(name); n != "" {
		return icons[n]
	}
	return nil
}

// Count is how many icons the set has.
func Count() int {
	once.Do(load)
	return len(icons)
}
