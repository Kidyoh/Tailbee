// Package web embeds the built single-page app (web/ → internal/web/dist) and serves it.
package web

import (
	"embed"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var dist embed.FS

const notBuilt = `<!doctype html><html><head><meta charset="utf-8"><title>Tailbee</title></head>
<body style="font-family:system-ui;background:#111318;color:#e8e9ed;display:grid;place-items:center;height:100vh;margin:0">
<div><h1>Tailbee API is running</h1><p>The web UI was not embedded in this build. Run <code>make web</code> then rebuild,
or use the API at <a style="color:#a78bfa" href="/api/v1/docs">/api/v1/docs</a>.</p></div></body></html>`

// Handler serves static assets, falling back to index.html for client-side routes.
// Hashed assets under /assets/ are cached forever; index.html is never cached.
func Handler() http.Handler {
	sub, _ := fs.Sub(dist, "dist")
	files := http.FileServer(http.FS(sub))
	_, err := fs.Stat(sub, "index.html")
	built := err == nil
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !built {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(notBuilt))
			return
		}
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p != "" && p != "index.html" {
			if info, err := fs.Stat(sub, p); err == nil && !info.IsDir() {
				if strings.HasPrefix(p, "assets/") || strings.HasPrefix(p, "fonts/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				} else {
					w.Header().Set("Cache-Control", "public, max-age=3600")
				}
				if serveBrotli(w, r, sub, p) {
					return
				}
				files.ServeHTTP(w, r)
				return
			}
			if strings.HasPrefix(p, "assets/") || path.Ext(p) != "" {
				http.NotFound(w, r)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		index, _ := fs.ReadFile(sub, "index.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(index)
	})
}

// serveBrotli serves the build-time precompressed .br sibling of p when the client accepts it.
func serveBrotli(w http.ResponseWriter, r *http.Request, fsys fs.FS, p string) bool {
	if !strings.Contains(r.Header.Get("Accept-Encoding"), "br") {
		return false
	}
	b, err := fs.ReadFile(fsys, p+".br")
	if err != nil {
		return false
	}
	h := w.Header()
	if ct := mime.TypeByExtension(path.Ext(p)); ct != "" {
		h.Set("Content-Type", ct)
	}
	h.Set("Content-Encoding", "br")
	h.Add("Vary", "Accept-Encoding")
	_, _ = w.Write(b)
	return true
}
