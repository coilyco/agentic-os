package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func gzipped(t *testing.T, text string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func fetchClient(t *testing.T, d *daemon, path, accept string) *http.Response {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, path, nil)
	if accept != "" {
		request.Header.Set("Accept-Encoding", accept)
	}
	recorder := httptest.NewRecorder()
	d.serveClient(recorder, request)
	return recorder.Result()
}

// A browser that accepts gzip gets the build's .gz twin, typed as the file it stands for,
// and one that does not gets the plain file (COI-4034).
func TestTheClientIsServedFromItsGzipTwinOnlyWhenTheRequestAcceptsGzip(t *testing.T) {
	script := "console.log('treehouse')"
	d := newDaemon(func(string, ...any) {})
	d.clientFS = fstest.MapFS{
		"index.html":            {Data: []byte("<html>page</html>")},
		"index.html.gz":         {Data: gzipped(t, "<html>page</html>")},
		"assets/app-1a2b.js":    {Data: []byte(script)},
		"assets/app-1a2b.js.gz": {Data: gzipped(t, script)},
		"small.css":             {Data: []byte("a{}")},
	}

	zipped := fetchClient(t, d, "/assets/app-1a2b.js", "br, gzip;q=0.8")
	body, _ := io.ReadAll(zipped.Body)
	if zipped.Header.Get("Content-Encoding") != "gzip" || zipped.Header.Get("Vary") != "Accept-Encoding" {
		t.Fatalf("headers: %v", zipped.Header)
	}
	if got := zipped.Header.Get("Content-Type"); got != mime.TypeByExtension(".js") {
		t.Fatalf("the twin should carry the script's type, got %q", got)
	}
	plain, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if text, _ := io.ReadAll(plain); string(text) != script {
		t.Fatalf("unzipped %q", text)
	}

	if page := fetchClient(t, d, "/", "gzip"); page.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("the root should serve index.html's twin: %v", page.Header)
	}

	for _, accept := range []string{"", "identity", "gzip;q=0", "br"} {
		raw := fetchClient(t, d, "/assets/app-1a2b.js", accept)
		text, _ := io.ReadAll(raw.Body)
		if raw.Header.Get("Content-Encoding") != "" || string(text) != script {
			t.Fatalf("accept %q should get the plain script: %v %q", accept, raw.Header, text)
		}
		if raw.Header.Get("Vary") != "Accept-Encoding" {
			t.Fatalf("accept %q: a file with a twin varies on Accept-Encoding: %v", accept, raw.Header)
		}
	}

	if small := fetchClient(t, d, "/small.css", "gzip"); small.Header.Get("Content-Encoding") != "" {
		t.Fatalf("a file with no twin is served plain: %v", small.Header)
	}
}
