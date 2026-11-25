//go:build embedui

package server

import (
	"bytes"
	"compress/gzip"
	"embed"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"
)

// webuiDist holds the statically-exported frontend (built with
// `cd web && npm run build:static`, then copied into server/webui/dist). Compiled
// into the binary only when building with `-tags embedui`. The `all:` prefix is
// required so Next's `_next/` asset dir (leading underscore) is included.
//
//go:embed all:webui/dist
var webuiDist embed.FS

// webuiHandler serves the embedded SPA. Public (no JWT) — auth is enforced
// client-side and on /api. Serves the exported per-route index.html files and
// falls back to index.html so client-side routing still resolves unknown paths.
//
// Performance: text assets are gzip-compressed once (lazily, then cached in
// memory — the embedded files never change for the life of the binary), and the
// content-hashed files under _next/static/ are marked immutable so browsers only
// ever download them once per build. HTML stays no-cache so a new build is
// picked up on the next load.
func (s *Server) webuiHandler() http.Handler {
	root, err := fs.Sub(webuiDist, "webui/dist")
	if err != nil {
		panic(err)
	}
	gz := &gzipCache{fsys: root}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p == "" || p == "." {
			p = "index.html"
		}
		// 1) exact file (assets: _next/*, favicon.ico, ...)
		// 2) route dir → <p>/index.html (trailingSlash export)
		// 3) <p>.html
		// 4) SPA fallback → index.html (handed to client-side routing)
		name := "index.html"
		for _, cand := range []string{p, p + "/index.html", p + ".html"} {
			if isRegularFile(root, cand) {
				name = cand
				break
			}
		}
		serveWebuiFile(w, r, root, gz, name)
	})
}

// serveWebuiFile writes one embedded file with cache headers and, when the
// client accepts it, a precompressed gzip body.
func serveWebuiFile(w http.ResponseWriter, r *http.Request, fsys fs.FS, gz *gzipCache, name string) {
	h := w.Header()
	if strings.HasPrefix(name, "_next/static/") {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "no-cache")
	}
	ext := path.Ext(name)
	if compressible(ext) {
		h.Add("Vary", "Accept-Encoding")
		if acceptsGzip(r) {
			if body, ok := gz.get(name); ok {
				if ct := mime.TypeByExtension(ext); ct != "" {
					h.Set("Content-Type", ct)
				}
				h.Set("Content-Encoding", "gzip")
				http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(body))
				return
			}
		}
	}
	http.ServeFileFS(w, r, fsys, name)
}

func isRegularFile(fsys fs.FS, name string) bool {
	st, err := fs.Stat(fsys, name)
	return err == nil && !st.IsDir()
}

func compressible(ext string) bool {
	switch ext {
	case ".js", ".css", ".html", ".txt", ".json", ".svg", ".map", ".xml", ".webmanifest":
		return true
	}
	return false
}

func acceptsGzip(r *http.Request) bool {
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		enc, q, _ := strings.Cut(strings.TrimSpace(part), ";")
		if strings.EqualFold(strings.TrimSpace(enc), "gzip") && strings.TrimSpace(q) != "q=0" {
			return true
		}
	}
	return false
}

// gzipCache compresses each embedded file at most once.
type gzipCache struct {
	fsys fs.FS
	m    sync.Map // name → []byte (nil = not worth compressing / unreadable)
}

func (c *gzipCache) get(name string) ([]byte, bool) {
	if v, ok := c.m.Load(name); ok {
		b := v.([]byte)
		return b, b != nil
	}
	b := c.compress(name)
	c.m.Store(name, b)
	return b, b != nil
}

func (c *gzipCache) compress(name string) []byte {
	f, err := c.fsys.Open(name)
	if err != nil {
		return nil
	}
	defer f.Close()
	raw, err := io.ReadAll(f)
	if err != nil || len(raw) < 1024 { // tiny files: gzip overhead isn't worth it
		return nil
	}
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if _, err := zw.Write(raw); err != nil || zw.Close() != nil {
		return nil
	}
	if buf.Len() >= len(raw) {
		return nil
	}
	return buf.Bytes()
}
