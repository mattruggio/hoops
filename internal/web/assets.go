package web

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"slices"
	"strings"

	"github.com/mattruggio/hoops/internal/web/views"
)

//go:embed static
var staticFS embed.FS

type asset struct {
	contentType string
	cache       string
	body        []byte
	gzipped     []byte
}

// assets serves every file under static/ at a URL with a content hash, so
// browsers can cache it forever. JS modules are exposed through a generated
// import map (no bundler, no Node). Files in static/public are served at the
// site root under their own names.
type assets struct {
	byPath map[string]*asset
	urls   map[string]string // "css/app.css" to its hashed URL
	views  views.Assets
	// importMapHash lets the content security policy allow the one inline
	// script.
	importMapHash string
}

func loadAssets() (*assets, error) {
	// Not every system's MIME table knows this one.
	if err := mime.AddExtensionType(".webmanifest", "application/manifest+json"); err != nil {
		return nil, err
	}
	a := &assets{byPath: map[string]*asset{}, urls: map[string]string{}}
	err := fs.WalkDir(staticFS, "static", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		body, err := staticFS.ReadFile(p)
		if err != nil {
			return err
		}
		name := strings.TrimPrefix(p, "static/")
		ext := path.Ext(name)
		f := &asset{contentType: mime.TypeByExtension(ext), cache: "public, max-age=31536000, immutable", body: body, gzipped: gzipBytes(body)}
		if rest, ok := strings.CutPrefix(name, "public/"); ok {
			f.cache = "public, max-age=86400"
			a.byPath["/"+rest] = f
			return nil
		}
		sum := sha256.Sum256(body)
		a.urls[name] = "/assets/" + strings.TrimSuffix(name, ext) + "-" + hex.EncodeToString(sum[:])[:10] + ext
		a.byPath[a.urls[name]] = f
		return nil
	})
	if err != nil {
		return nil, err
	}

	imports := map[string]string{
		"@hotwired/turbo":    a.urls["js/turbo.js"],
		"@hotwired/stimulus": a.urls["js/stimulus.js"],
	}
	for name, url := range a.urls {
		if strings.HasPrefix(name, "js/controllers/") {
			imports[strings.TrimSuffix(strings.TrimPrefix(name, "js/"), ".js")] = url
		}
	}
	importMap, err := json.Marshal(map[string]any{"imports": imports})
	if err != nil {
		return nil, err
	}
	a.views = views.Assets{Stylesheet: a.urls["css/app.css"], Entry: a.urls["js/app.js"], ImportMap: string(importMap)}
	for _, url := range imports {
		a.views.Preloads = append(a.views.Preloads, url)
	}
	slices.Sort(a.views.Preloads)
	sum := sha256.Sum256(importMap)
	a.importMapHash = fmt.Sprintf("'sha256-%s'", base64.StdEncoding.EncodeToString(sum[:]))
	return a, nil
}

// serve answers the request if it is for a static file.
func (a *assets) serve(w http.ResponseWriter, r *http.Request) bool {
	f, ok := a.byPath[r.URL.Path]
	if !ok || r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	h := w.Header()
	h.Set("Content-Type", f.contentType)
	h.Set("Cache-Control", f.cache)
	h.Set("Vary", "Accept-Encoding")
	body := f.body
	if f.gzipped != nil && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		h.Set("Content-Encoding", "gzip")
		body = f.gzipped
	}
	w.Write(body)
	return true
}

func gzipBytes(body []byte) []byte {
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	zw.Write(body)
	zw.Close()
	if buf.Len() >= len(body)*9/10 {
		return nil
	}
	return buf.Bytes()
}
