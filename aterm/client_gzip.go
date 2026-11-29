package main

import (
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
)

// serveGzipTwin answers with a file's build-written .gz twin if the request accepts gzip
// (COI-4034), and reports whether it did, so any other request reaches the file server.
func serveGzipTwin(w http.ResponseWriter, r *http.Request, fsys fs.FS) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "" || strings.HasSuffix(r.URL.Path, "/") {
		name = path.Join(name, "index.html")
	}
	if strings.HasSuffix(name, ".gz") || !fs.ValidPath(name) {
		return false
	}
	twin, err := fsys.Open(name + ".gz")
	if err != nil {
		return false
	}
	defer twin.Close()
	info, err := twin.Stat()
	seeker, seekable := twin.(io.ReadSeeker)
	if err != nil || info.IsDir() || !seekable {
		return false
	}
	w.Header().Add("Vary", "Accept-Encoding")
	if !acceptsGzip(r.Header.Values("Accept-Encoding")) {
		return false
	}
	kind := mime.TypeByExtension(path.Ext(name))
	if kind == "" {
		kind = "application/octet-stream"
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Content-Encoding", "gzip")
	http.ServeContent(w, r, name, info.ModTime(), seeker)
	return true
}

// acceptsGzip reads Accept-Encoding for gzip, or *, with a nonzero q.
func acceptsGzip(values []string) bool {
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			coding, params, _ := strings.Cut(strings.TrimSpace(part), ";")
			coding = strings.ToLower(strings.TrimSpace(coding))
			if coding != "gzip" && coding != "*" {
				continue
			}
			if q, ok := strings.CutPrefix(strings.ReplaceAll(params, " ", ""), "q="); ok {
				if weight, err := strconv.ParseFloat(q, 64); err == nil && weight == 0 {
					continue
				}
			}
			return true
		}
	}
	return false
}
