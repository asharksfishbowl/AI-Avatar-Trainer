package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
)

// registerStatic serves web/static with content-hashed asset URLs so browsers
// never mix cached CSS/JS modules from an older build with new HTML.
func (s *Server) registerStatic(dir string) {
	ver, indexHTML := prepareStatic(dir)
	files := http.FileServer(http.Dir(dir))

	s.Mux.HandleFunc("GET /assets/{ver}/{path...}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("ver") == ver {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-store, max-age=0")
		}
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/" + r.PathValue("path")
		files.ServeHTTP(w, r2)
	})

	s.Mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store, max-age=0")
		if r.URL.Query().Get("fresh") != "" {
			w.Header().Set("Clear-Site-Data", `"cache"`)
		}
		if (r.URL.Path == "/" || r.URL.Path == "/index.html") && len(indexHTML) > 0 {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(indexHTML)
			return
		}
		files.ServeHTTP(w, r)
	})
}

func prepareStatic(dir string) (string, []byte) {
	var paths []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			paths = append(paths, p)
		}
		return nil
	})
	sort.Strings(paths)

	h := sha256.New()
	for _, p := range paths {
		rel, _ := filepath.Rel(dir, p)
		h.Write([]byte(rel))
		if b, err := os.ReadFile(p); err == nil {
			h.Write(b)
		}
	}
	sum := hex.EncodeToString(h.Sum(nil))[:12]

	raw, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		return sum, nil
	}
	prefix := []byte("/assets/" + sum + "/")
	out := bytes.ReplaceAll(raw, []byte(`href="/styles.css"`), append(append([]byte(`href="`), prefix...), []byte(`styles.css"`)...))
	out = bytes.ReplaceAll(out, []byte(`src="/app.js"`), append(append([]byte(`src="`), prefix...), []byte(`app.js"`)...))
	return sum, out
}
