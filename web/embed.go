// Package web contains the browser single-page application embedded in the
// server binary. Keeping the frontend embedded means deployment is a single
// Linux executable with no Node.js runtime or static-file directory required.
package web

import (
	"bytes"
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

//go:embed index.html app.js styles.css
var assets embed.FS

// Handler serves the embedded SPA and falls back to index.html for non-asset
// paths, which leaves room for client-side routes later.
func Handler() http.Handler {
	sub, err := fs.Sub(assets, ".")
	if err != nil {
		panic(err)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		clean := path.Clean("/" + strings.TrimPrefix(r.URL.Path, "/"))
		if clean == "/" {
			clean = "/index.html"
		}
		name := strings.TrimPrefix(clean, "/")
		data, readErr := fs.ReadFile(sub, name)
		if readErr != nil {
			// Only extensionless paths fall back to the SPA shell. Missing
			// assets should stay 404s rather than masquerade as HTML.
			if strings.Contains(path.Base(name), ".") {
				http.NotFound(w, r)
				return
			}
			data, readErr = fs.ReadFile(sub, "index.html")
			if readErr != nil {
				http.Error(w, "frontend unavailable", http.StatusInternalServerError)
				return
			}
			clean = "/index.html"
		}

		switch path.Ext(clean) {
		case ".html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
		case ".js":
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		case ".css":
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
		default:
			w.Header().Set("Content-Type", "application/octet-stream")
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, clean, time.Time{}, bytes.NewReader(data))
	})
}
