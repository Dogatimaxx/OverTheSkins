// Package site embeds the documentation and playground website.
package site

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"net/http"
	"regexp"
	"strings"
)

//go:embed static
var files embed.FS

type asset struct {
	raw, gz []byte
	etag    string
	ctype   string
}

var assets = map[string]*asset{}

var types = map[string]string{
	"index.html":           "text/html; charset=utf-8",
	"styles.css":           "text/css; charset=utf-8",
	"script.js":            "text/javascript; charset=utf-8",
	"favicon.svg":          "image/svg+xml",
	"skinview3d.bundle.js": "text/javascript; charset=utf-8",
}

func init() {
	for name, ct := range types {
		raw, err := files.ReadFile("static/" + name)
		if err != nil {
			panic(err)
		}
		assets[name] = &asset{raw: raw, gz: compress(raw), etag: etagOf(raw), ctype: ct}
	}
}

func compress(b []byte) []byte {
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	zw.Write(b)
	zw.Close()
	return buf.Bytes()
}

func etagOf(b []byte) string {
	sum := sha256.Sum256(b)
	return `"` + hex.EncodeToString(sum[:8]) + `"`
}

// WantsHTML reports whether the client is a browser asking for a page.
func WantsHTML(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}

const csp = "default-src 'self'; script-src 'self'; style-src 'self'; img-src * data: blob:; " +
	"connect-src *; frame-src *; object-src 'none'; base-uri 'none'; form-action 'none'"

// Serve writes one embedded file, gzip-compressed when the client accepts it, with an ETag.
func Serve(w http.ResponseWriter, r *http.Request, name string) {
	a := assets[name]
	if a == nil {
		http.NotFound(w, r)
		return
	}
	write(w, r, a.ctype, a.etag, a.raw, a.gz, name == "index.html")
}

var originRe = regexp.MustCompile(`^[A-Za-z0-9.\-:]+$`)

// ServeIndex serves index.html with absolute social-preview URLs filled in from the request host.
func ServeIndex(w http.ResponseWriter, r *http.Request) {
	a := assets["index.html"]
	scheme := "http"
	if r.Header.Get("X-Forwarded-Proto") == "https" || r.TLS != nil {
		scheme = "https"
	}
	host := r.Host
	if !originRe.MatchString(host) {
		Serve(w, r, "index.html")
		return
	}
	body := bytes.ReplaceAll(a.raw, []byte("{{ORIGIN}}"), []byte(scheme+"://"+host))
	var gz []byte
	if acceptsGzip(r) {
		gz = compress(body)
	}
	write(w, r, a.ctype, etagOf(body), body, gz, true)
}

func acceptsGzip(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept-Encoding"), "gzip")
}

func write(w http.ResponseWriter, r *http.Request, ctype, etag string, raw, gz []byte, page bool) {
	h := w.Header()
	h.Set("Content-Type", ctype)
	h.Set("Cache-Control", "public, max-age=300")
	h.Set("Vary", "Accept-Encoding")
	h.Set("ETag", etag)
	if page {
		h.Set("Content-Security-Policy", csp)
	}
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	body := raw
	if gz != nil && acceptsGzip(r) {
		h.Set("Content-Encoding", "gzip")
		body = gz
	}
	h.Set("Content-Length", itoa(len(body)))
	if r.Method != http.MethodHead {
		w.Write(body)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for ; n > 0; n /= 10 {
		i--
		b[i] = byte('0' + n%10)
	}
	return string(b[i:])
}
