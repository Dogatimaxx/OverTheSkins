// Package site embeds the documentation and playground website.
package site

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed static
var files embed.FS

// Static holds index.html, styles.css and script.js.
var Static, _ = fs.Sub(files, "static")

// WantsHTML reports whether the client is a browser asking for a page.
func WantsHTML(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}

// Serve writes one embedded file.
func Serve(w http.ResponseWriter, r *http.Request, name string) {
	w.Header().Set("Cache-Control", "public, max-age=300")
	http.ServeFileFS(w, r, Static, name)
}
