//go:build !embedweb

package web

import "io/fs"

// Dist returns nil: this binary was built without the frontend. In
// development Vite serves it on :5173 and proxies /api here.
func Dist() fs.FS { return nil }
