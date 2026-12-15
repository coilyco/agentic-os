package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	publicIP  = "93.184.215.14"
	privateIP = "10.0.0.5"
)

var testPNG = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR")

// fakeWeb serves every name from one TLS server, and records what was asked and dialed.
// The guard under test sits between the lookup and the dial, both faked.
type fakeWeb struct {
	server *httptest.Server
	mu     sync.Mutex
	names  map[string][][]string // host to its successive DNS answers, the last repeating
	local  []netip.Prefix
	dialed []string
	asked  []*http.Request
}

func newFakeWeb(t *testing.T, handler http.HandlerFunc) *fakeWeb {
	t.Helper()
	web := &fakeWeb{names: map[string][][]string{}}
	web.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.mu.Lock()
		web.asked = append(web.asked, r.Clone(context.Background()))
		web.mu.Unlock()
		handler(w, r)
	}))
	t.Cleanup(web.server.Close)
	return web
}

func (f *fakeWeb) previewer(skip ...string) *previewer {
	roots := x509.NewCertPool()
	roots.AddCert(f.server.Certificate())
	return newPreviewer(skip, previewNet{
		lookup: func(_ context.Context, host string) ([]netip.Addr, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			answers := f.names[host]
			switch {
			case len(answers) == 0:
				answers = [][]string{{publicIP}}
			case len(answers) > 1:
				f.names[host] = answers[1:]
			}
			var out []netip.Addr
			for _, each := range answers[0] {
				out = append(out, netip.MustParseAddr(each))
			}
			return out, nil
		},
		local: func() ([]netip.Prefix, error) { return f.local, nil },
		dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			f.mu.Lock()
			f.dialed = append(f.dialed, address)
			f.mu.Unlock()
			return (&net.Dialer{}).DialContext(ctx, network, f.server.Listener.Addr().String())
		},
		tls: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
	})
}

func (f *fakeWeb) saw() (dialed []string, asked []*http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.dialed), slices.Clone(f.asked)
}

// withPassword is an https address carrying a user and password, built so no literal
// in this file reads as a credential.
func withPassword(host string) string {
	return (&url.URL{Scheme: "https", User: url.UserPassword("user", "pw"), Host: host, Path: "/"}).String()
}

func htmlPage(w http.ResponseWriter, head string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, "<!doctype html><html><head>%s</head><body></body></html>", head)
}

// COI-4809: the refusals are the point, so every range the spec names is here.
func TestOnlyAPublicAddressIsPublic(t *testing.T) {
	local := []netip.Prefix{netip.MustParsePrefix("2600:1f00:aaaa::/64"), netip.MustParsePrefix("52.1.2.0/24")}
	for _, refused := range []string{
		"127.0.0.1", "127.255.0.1", "::1", "0.0.0.0", "0.1.2.3", "::", "10.0.0.1", "172.16.0.1", "172.31.255.255",
		"192.168.1.1", "169.254.169.254", "169.254.0.1", "fe80::1", "100.64.0.1", "100.100.100.200", "100.127.255.255",
		"fc00::1", "fd00:ec2::254", "fd7a:115c:a1e0::1", "224.0.0.1", "239.255.255.250", "ff02::1", "255.255.255.255",
		"240.0.0.1", "192.0.0.192", "198.18.0.1", "203.0.113.9", "168.63.129.16",
		"::ffff:127.0.0.1", "::ffff:10.0.0.1", "::ffff:169.254.169.254", "::127.0.0.1", "64:ff9b::a00:1",
		"2002:a00:1::1", "2001::1", "2001:db8::1", "100::1", "fe80::1%eth0",
		"2600:1f00:aaaa::5", "52.1.2.200",
	} {
		if publicAddr(netip.MustParseAddr(refused), local) {
			t.Errorf("%s is taken for public", refused)
		}
	}
	for _, allowed := range []string{publicIP, "8.8.8.8", "100.63.255.255", "100.128.0.1", "172.32.0.1", "2606:4700::1111", "::ffff:8.8.8.8", "2600:1f00:bbbb::5"} {
		if !publicAddr(netip.MustParseAddr(allowed), local) {
			t.Errorf("%s is refused", allowed)
		}
	}
}

// The host's own lookup and interfaces, with only the dial watched: no name here needs
// the network.
func TestAnAddressThatIsNotPublicIsNeverDialed(t *testing.T) {
	var dials []string
	p := newPreviewer(nil, previewNet{dial: func(_ context.Context, _, address string) (net.Conn, error) {
		dials = append(dials, address)
		return nil, os.ErrDeadlineExceeded
	}})
	for _, address := range []string{
		"https://127.0.0.1/", "https://[::1]/", "https://localhost/", "https://169.254.169.254/latest/meta-data/",
		"https://100.100.100.100/", "https://192.168.0.1/", "https://[fd00:ec2::254]/", "https://[::ffff:127.0.0.1]/",
		"https://0.0.0.0/",
		// Refused before any lookup.
		"http://example.com/", withPassword("example.com"), "https://user@example.com/",
		"https://example.com:8443/", "ftp://example.com/", "file:///etc/passwd", "https:///path", "not a url at all",
		"https://example.com/" + strings.Repeat("a", previewURLBytes),
	} {
		if got := p.preview(address); got.State != previewRefused || got.URL != address {
			t.Errorf("%.60s = %s, want refused and the address echoed", address, got.State)
		}
	}
	if len(dials) != 0 {
		t.Fatalf("dialed: %v", dials)
	}
}

func TestACardIsReadAndSaysNothingAboutWhoAsked(t *testing.T) {
	web := newFakeWeb(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			http.SetCookie(w, &http.Cookie{Name: "seen", Value: "1"})
			http.Redirect(w, r, "https://b.example.com/page", http.StatusFound)
		case "/page":
			htmlPage(w, `<title>plain title</title>
				<meta property="og:title" content="A&amp;B  `+"\x07"+` card">
				<meta name="description" content="`+strings.Repeat("d", 400)+`">
				<meta property="og:site_name" content="Example">
				<meta property="og:image" content="/card.png">`)
		case "/card.png":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write(testPNG)
		}
	})
	got := web.previewer().preview("https://a.example.com/start")
	if got.State != previewOK || got.URL != "https://a.example.com/start" || got.Title != "A&B card" || got.Site != "Example" {
		t.Fatalf("card: %+v", got)
	}
	if n := len([]rune(got.Description)); n != 300 {
		t.Fatalf("description cut to %d", n)
	}
	if got.Image == nil || got.Image.Type != "image/png" || !bytes.Equal(got.Image.Data, testPNG) {
		t.Fatalf("image told from the bytes: %+v", got.Image)
	}
	dialed, asked := web.saw()
	if !slices.Equal(dialed, []string{publicIP + ":443", publicIP + ":443", publicIP + ":443"}) {
		t.Fatalf("each request dials the address it checked: %v", dialed)
	}
	for _, request := range asked {
		for _, header := range []string{"Cookie", "Authorization", "Referer", "Proxy-Authorization"} {
			if value := request.Header.Get(header); value != "" {
				t.Errorf("%s sent %s: %q", request.URL.Path, header, value)
			}
		}
		if request.UserAgent() != previewAgent {
			t.Errorf("user agent %q", request.UserAgent())
		}
	}
}

func TestARedirectIsCheckedAsTheFirstRequestIs(t *testing.T) {
	for name, to := range map[string]string{
		"to a name that is private": "https://inside.example.com/",
		"to a private literal":      "https://169.254.169.254/latest/meta-data/",
		"to plain http":             "http://b.example.com/",
		"to a user and password":    withPassword("b.example.com"),
		"to another port":           "https://b.example.com:8443/",
		"to a skipped domain":       "https://deep.skipped.example.com/",
		"to the same name, rebound": "https://a.example.com/next",
	} {
		t.Run(name, func(t *testing.T) {
			web := newFakeWeb(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/" || r.Host != "a.example.com" {
					t.Errorf("the refused target was asked: %s%s", r.Host, r.URL.Path)
				}
				http.Redirect(w, r, to, http.StatusMovedPermanently)
			})
			web.names["inside.example.com"] = [][]string{{privateIP}}
			web.names["169.254.169.254"] = [][]string{{"169.254.169.254"}}
			if name == "to the same name, rebound" {
				web.names["a.example.com"] = [][]string{{publicIP}, {privateIP}}
			}
			if got := web.previewer("skipped.example.com").preview("https://a.example.com/"); got.State != previewRefused {
				t.Fatalf("state %s", got.State)
			}
			if dialed, _ := web.saw(); len(dialed) != 1 {
				t.Fatalf("only the first request dials: %v", dialed)
			}
		})
	}
}

func TestANameWithAnyPrivateAnswerIsRefused(t *testing.T) {
	web := newFakeWeb(t, func(w http.ResponseWriter, _ *http.Request) { htmlPage(w, "<title>x</title>") })
	web.names["mixed.example.com"] = [][]string{{publicIP, privateIP}}
	web.names["tailnet.example.com"] = [][]string{{"100.101.102.103"}}
	web.names["near.example.com"] = [][]string{{publicIP}}
	web.local = []netip.Prefix{netip.MustParsePrefix(publicIP + "/32")}
	p := web.previewer()
	for _, host := range []string{"mixed", "tailnet", "near"} {
		if got := p.preview("https://" + host + ".example.com/"); got.State != previewRefused {
			t.Errorf("%s: %s", host, got.State)
		}
	}
	if dialed, _ := web.saw(); len(dialed) != 0 {
		t.Fatalf("dialed: %v", dialed)
	}
}

func TestAPictureIsHeldToTheSameRulesAndLeftOutWhenItIsNot(t *testing.T) {
	big := append(slices.Clone(testPNG), make([]byte, previewImageBytes)...)
	for name, each := range map[string]struct {
		src  string
		body []byte
	}{
		"on a private name": {src: "https://inside.example.com/a.png", body: testPNG},
		"plain http":        {src: "http://a.example.com/a.png", body: testPNG},
		"too large":         {src: "/a.png", body: big},
		"svg":               {src: "/a.svg", body: []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"/>`)},
		"a page":            {src: "/a.png", body: []byte("<html>")},
	} {
		t.Run(name, func(t *testing.T) {
			web := newFakeWeb(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/" {
					htmlPage(w, `<title>kept</title><meta property="og:image" content="`+each.src+`">`)
					return
				}
				w.Header().Set("Content-Type", "image/png")
				// Flushed first, so the size is not declared and the read has to bound it.
				w.(http.Flusher).Flush()
				_, _ = w.Write(each.body)
			})
			web.names["inside.example.com"] = [][]string{{privateIP}}
			got := web.previewer().preview("https://a.example.com/")
			if got.State != previewOK || got.Title != "kept" || got.Image != nil {
				t.Fatalf("the rest still answers, with no picture: %+v", got)
			}
		})
	}
}

func TestWhatAPageAnswersDecidesTheState(t *testing.T) {
	web := newFakeWeb(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/untitled":
			htmlPage(w, `<meta property="og:description" content="words with no title">`)
		case "/json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"title":"no"}`))
		case "/missing":
			w.WriteHeader(http.StatusNotFound)
			htmlPage(w, "<title>not found</title>")
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		case "/after-head":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<head><title>head only</title><script>"</head>"</script></head><meta property="og:title" content="from the body">`))
		case "/past-the-cap":
			htmlPage(w, "<!--"+strings.Repeat("x", previewPageBytes)+"--><title>too far</title>")
		case "/latin1":
			w.Header().Set("Content-Type", "text/html; charset=iso-8859-1")
			_, _ = w.Write([]byte("<title>\xe9t\xe9</title>"))
		case "/no-charset":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<head>" + strings.Repeat(" ", 2048) + "<title>café</title></head>"))
		}
	})
	p := web.previewer()
	for path, want := range map[string]struct{ state, title string }{
		"/untitled":     {state: previewNone},
		"/json":         {state: previewNone},
		"/missing":      {state: previewUnavailable},
		"/loop":         {state: previewUnavailable},
		"/after-head":   {state: previewOK, title: "head only"},
		"/past-the-cap": {state: previewNone},
		"/latin1":       {state: previewOK, title: "été"},
		"/no-charset":   {state: previewOK, title: "café"},
	} {
		got := p.preview("https://a.example.com" + path)
		if got.State != want.state || got.Title != want.title {
			t.Errorf("%s = %s %q, want %s %q", path, got.State, got.Title, want.state, want.title)
		}
	}
	_, asked := web.saw()
	loops := 0
	for _, request := range asked {
		if request.URL.Path == "/loop" {
			loops++
		}
	}
	if loops != previewRedirects+1 {
		t.Fatalf("one request and %d redirects, asked %d times", previewRedirects, loops)
	}
}

func TestASlowPageIsUnavailableInTime(t *testing.T) {
	wait := previewWait
	t.Cleanup(func() { previewWait = wait })
	previewWait = 200 * time.Millisecond
	release := make(chan struct{})
	web := newFakeWeb(t, func(http.ResponseWriter, *http.Request) { <-release })
	t.Cleanup(func() { close(release) })
	start := time.Now()
	if got := web.previewer().preview("https://a.example.com/"); got.State != previewUnavailable {
		t.Fatalf("state %s", got.State)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("took %s", took)
	}
}

func TestAPreviewIsReusedAndTheCacheIsCapped(t *testing.T) {
	var recovered atomic.Bool
	web := newFakeWeb(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/down" && !recovered.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		htmlPage(w, "<title>x</title>")
	})
	p := web.previewer()
	age := func(address string, by time.Duration) {
		p.mu.Lock()
		p.cache[address].at = p.cache[address].at.Add(-by)
		p.mu.Unlock()
	}
	ok, down := "https://a.example.com/ok", "https://a.example.com/down"
	for _, step := range []struct {
		address string
		older   time.Duration
		asked   int
	}{
		{ok, 0, 1}, {ok, previewRetry, 1}, {ok, previewFresh, 2},
		{down, 0, 3}, {down, 0, 3}, {down, previewRetry, 4},
		// Each failure in a row doubles the wait, up to previewRetryMax.
		{down, previewRetry, 4}, {down, previewRetry, 5},
		{down, 4 * previewRetry, 6}, {down, 8 * previewRetry, 7}, {down, previewRetryMax, 8},
	} {
		if step.older > 0 {
			age(step.address, step.older)
		}
		p.preview(step.address)
		if _, asked := web.saw(); len(asked) != step.asked {
			t.Fatalf("%s aged %s: %d requests, want %d", step.address, step.older, len(asked), step.asked)
		}
	}
	// One good answer forgets the failures before it.
	recovered.Store(true)
	age(down, previewRetryMax)
	p.preview(down)
	recovered.Store(false)
	age(down, previewFresh)
	p.preview(down)
	age(down, previewRetry)
	p.preview(down)
	if _, asked := web.saw(); len(asked) != 11 {
		t.Fatalf("after a recovery: %d requests, want 11", len(asked))
	}
	for i := range previewCacheMax + 5 {
		p.preview(fmt.Sprintf("https://a.example.com/%d", i))
	}
	if len(p.cache) > previewCacheMax {
		t.Fatalf("the cache holds %d", len(p.cache))
	}
}

func TestLinkPreviewFrameIsGatedToTheOperator(t *testing.T) {
	d, _ := wsDaemon(t)
	d.local().passkeys, _ = newPasskeyStore("", passkeyRPID, []string{passkeyOrigin})
	operator := peerStanding{pids: []int{os.Getpid()}}
	ask := frame{Type: "link_preview", ID: "a", URL: "https://a.example.com/"}

	off := pipeClient(t, d, operator)
	if welcome := nextFrame(t, off, "welcome"); slices.Contains(welcome.Features, linkPreviewFeature) {
		t.Fatalf("turned off, no feature: %+v", welcome.Features)
	}
	if refusal, err := off.request(ask); err == nil || refusal.Reason != reasonNotConfigured {
		t.Fatalf("turned off: %+v, %v", refusal, err)
	}

	web := newFakeWeb(t, func(w http.ResponseWriter, _ *http.Request) { htmlPage(w, "<title>x</title>") })
	d.previews = web.previewer()
	device := pipeClient(t, d, peerStanding{web: true, remote: true})
	if welcome := nextFrame(t, device, "welcome"); !slices.Contains(welcome.Features, linkPreviewFeature) {
		t.Fatalf("welcome: %+v", welcome.Features)
	}
	if refusal, err := device.request(ask); err == nil || refusal.Reason != reasonPasskeyRequired {
		t.Fatalf("a locked device: %+v, %v", refusal, err)
	}

	client := pipeClient(t, d, operator)
	nextFrame(t, client, "welcome")
	if err := client.write(ask); err != nil {
		t.Fatal(err)
	}
	reply := nextFrame(t, client, "link_preview")
	if reply.ID != "a" || reply.Preview == nil || reply.Preview.State != previewOK || reply.Preview.URL != ask.URL {
		t.Fatalf("reply: %+v %+v", reply, reply.Preview)
	}

	// From here this process is a seat, which may not choose what the host fetches.
	wsSession(t, d, true)
	_, before := web.saw()
	inside := pipeClient(t, d, operator)
	nextFrame(t, inside, "welcome")
	refusal, err := inside.request(frame{Type: "link_preview", ID: "b", URL: "https://a.example.com/other"})
	if err == nil || refusal.Reason != reasonSessionDescendant {
		t.Fatalf("a process inside a seat: %+v, %v", refusal, err)
	}
	if _, after := web.saw(); len(after) != len(before) {
		t.Fatalf("a refused ask reached the site")
	}
}

// The daemon's own wiring, on the host's own network: a literal needs none.
func TestTheDaemonRefusesALoopbackAddressAsStarted(t *testing.T) {
	testDaemonWith(t, daemonOptions{LinkPreviews: true})
	client := dialTest(t)
	if err := client.c.write(frame{Type: "link_preview", ID: "a", URL: "https://127.0.0.1/"}); err != nil {
		t.Fatal(err)
	}
	reply := nextFrame(t, client.c, "link_preview")
	if reply.Preview == nil || reply.Preview.State != previewRefused {
		t.Fatalf("reply: %+v", reply)
	}
}
