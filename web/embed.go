//go:build embedweb

// Package web holds the built frontend (dist/), embedded into the server
// binary when it is built with -tags embedweb (see the Makefile).
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Dist returns the built frontend, or nil when it was not embedded.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}
