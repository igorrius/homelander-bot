// Package web embeds the built React app (web/dist) into the Go binary.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Dist returns the built app; it holds only .gitkeep until `npm run build` ran.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}

//go:embed src/locales/*.json
var locales embed.FS

// Locales returns the site's texts, <locale>.json per language, for
// translating the site into a language pack.
func Locales() fs.FS {
	sub, err := fs.Sub(locales, "src/locales")
	if err != nil {
		panic(err)
	}
	return sub
}
