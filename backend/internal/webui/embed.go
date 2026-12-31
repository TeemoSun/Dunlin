// Package webui embeds and serves Dunlin's built React front-end.
//
// The production bundle lives in the embedded directory "dist". Go's go:embed
// cannot reference files outside the module root (backend/), so the front-end
// build output is copied into internal/webui/dist by `make sync-web` (or by
// the Docker front-end build stage) before `go build`. Only a .gitkeep file is
// committed there; a fresh checkout therefore builds a binary that serves the
// explanatory placeholder page from the embedded "placeholder" directory until
// `make build` (or the Docker image) brings in the real bundle.
package webui

import (
	"embed"
	"io/fs"
)

// distFS holds the built front-end copied into dist/ before compilation.
//
//go:embed all:dist
var distFS embed.FS

// placeholderFS holds the page served when the binary was built from a fresh
// checkout without a front-end bundle. It is intentionally separate from
// dist/ so that a real build always replaces the placeholder wholesale.
//
//go:embed placeholder
var placeholderFS embed.FS

// Dist returns the embedded front-end build output. It contains only the
// .gitkeep marker when the front-end was not built; call HasIndex to check.
func Dist() fs.FS {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		// The directory is embedded and always exists.
		panic("webui: embedded dist directory missing: " + err.Error())
	}
	return sub
}

// Placeholder returns the embedded "frontend not built" page.
func Placeholder() fs.FS {
	sub, err := fs.Sub(placeholderFS, "placeholder")
	if err != nil {
		panic("webui: embedded placeholder directory missing: " + err.Error())
	}
	return sub
}

// HasIndex reports whether f contains a root index.html, i.e. whether it is a
// usable front-end bundle rather than an empty or placeholder tree.
func HasIndex(f fs.FS) bool {
	if f == nil {
		return false
	}
	info, err := fs.Stat(f, "index.html")
	return err == nil && !info.IsDir()
}
