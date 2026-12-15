package main

// Reads a web address's OpenGraph card for a message the operator sent (COI-4809).
// The frame and the limits: tooling-aterm-client/references/link-preview.md.

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"
)

const (
	linkPreviewFeature = "link-preview"
	linkPreviewsEnv    = "ATERM_LINK_PREVIEWS"
	linkPreviewSkipEnv = "ATERM_LINK_PREVIEW_SKIP"

	previewOK          = "ok"
	previewNone        = "none"
	previewRefused     = "refused"
	previewUnavailable = "unavailable"

	previewRedirects  = 3
	previewPageBytes  = 512 << 10
	previewImageBytes = 400_000
	previewURLBytes   = 2048
	previewCacheMax   = 64
	previewParallel   = 4
	// Generic on purpose: the site being read learns nothing about who asked.
	previewAgent = "Mozilla/5.0 (compatible; LinkPreview/1.0)"
)

// Variables so a test need not wait them out.
var (
	previewWait    = 10 * time.Second
	previewConnect = 3 * time.Second
	previewFresh   = 10 * time.Minute
	previewRetry   = time.Minute
	// An address that keeps failing doubles its wait up to this.
	previewRetryMax = 15 * time.Minute
)

var (
	errPreviewRefused   = errors.New("an address the daemon will not fetch")
	errPreviewRedirects = errors.New("too many redirects")
)

// What IPv4 keeps for itself: this host, private and shared space (the tailnet is in
// 100.64/10), link-local with cloud metadata, documentation, multicast and reserved.
var previewRefused4 = prefixes(
	"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
	"192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16", "198.18.0.0/15",
	"198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4",
	// Azure's host service, in public space.
	"168.63.129.16/32",
)

// IPv6 is allowed only from global unicast, less the ranges in it that carry an IPv4
// address inside them (Teredo, 6to4) or are kept for documentation.
var (
	previewGlobal6  = netip.MustParsePrefix("2000::/3")
	previewRefused6 = prefixes("2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20")
)

func prefixes(all ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(all))
	for i, each := range all {
		out[i] = netip.MustParsePrefix(each)
	}
	return out
}

// publicAddr reports whether addr is on the public internet and not on this host's own
// networks, which local lists.
func publicAddr(addr netip.Addr, local []netip.Prefix) bool {
	addr = addr.Unmap()
	holds := func(prefix netip.Prefix) bool { return prefix.Contains(addr) }
	switch {
	case !addr.IsValid() || addr.Zone() != "":
		return false
	case addr.Is4():
		if slices.ContainsFunc(previewRefused4, holds) {
			return false
		}
	case !previewGlobal6.Contains(addr) || slices.ContainsFunc(previewRefused6, holds):
		return false
	}
	return !slices.ContainsFunc(local, holds)
}

// hostNetworks is each interface's network, so a neighbor on a public range is refused
// too. A mask wider than a real network names only the address itself.
func hostNetworks() ([]netip.Prefix, error) {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	var out []netip.Prefix
	for _, address := range addresses {
		network, ok := address.(*net.IPNet)
		if !ok {
			continue
		}
		addr, ok := netip.AddrFromSlice(network.IP)
		if !ok {
			continue
		}
		addr = addr.Unmap()
		bits, _ := network.Mask.Size()
		if (addr.Is4() && bits < 16) || (addr.Is6() && bits < 48) {
			bits = addr.BitLen()
		}
		if prefix, err := addr.Prefix(bits); err == nil {
			out = append(out, prefix)
		}
	}
	return out, nil
}

// previewNet is the network a fetch runs on. A zero field is the host's own.
type previewNet struct {
	lookup func(context.Context, string) ([]netip.Addr, error)
	local  func() ([]netip.Prefix, error)
	dial   func(context.Context, string, string) (net.Conn, error)
	tls    *tls.Config
}

type previewImage struct {
	Type string `json:"type"`
	Data []byte `json:"data"`
}

type linkPreview struct {
	URL         string        `json:"url"`
	State       string        `json:"state"`
	Title       string        `json:"title,omitempty"`
	Description string        `json:"description,omitempty"`
	Site        string        `json:"site,omitempty"`
	Image       *previewImage `json:"image,omitempty"`
}

// previewLookup is one address's answer, or the fetch for it still in flight.
type previewLookup struct {
	done    chan struct{}
	preview linkPreview
	at      time.Time
	// Unavailable answers in a row, set before done closes.
	failures int
}

// current is in flight, or answered recently enough to say again.
func (l *previewLookup) current() bool {
	select {
	case <-l.done:
	default:
		return true
	}
	keep := previewRetry
	if l.preview.State == previewOK || l.preview.State == previewNone {
		keep = previewFresh
	} else {
		for i := 1; i < l.failures && keep < previewRetryMax; i++ {
			keep *= 2
		}
		keep = min(keep, previewRetryMax)
	}
	return time.Since(l.at) < keep
}

type previewer struct {
	net    previewNet
	skip   []string
	client *http.Client
	slots  chan struct{}
	mu     sync.Mutex
	cache  map[string]*previewLookup
}

// newPreviewer fetches nothing from a domain in skip or under one.
func newPreviewer(skip []string, network previewNet) *previewer {
	if network.lookup == nil {
		network.lookup = func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		}
	}
	if network.local == nil {
		network.local = hostNetworks
	}
	if network.dial == nil {
		network.dial = (&net.Dialer{}).DialContext
	}
	p := &previewer{net: network, slots: make(chan struct{}, previewParallel), cache: map[string]*previewLookup{}}
	for _, domain := range skip {
		if domain = strings.ToLower(strings.Trim(strings.TrimSpace(domain), ".")); domain != "" {
			p.skip = append(p.skip, domain)
		}
	}
	p.client = &http.Client{
		// No Jar, so no cookie. No Proxy, so the address checked is the one reached. No
		// kept connection, so every request is checked afresh.
		Transport: &http.Transport{
			DialContext: p.dialPublic, DisableKeepAlives: true, TLSClientConfig: network.tls,
			MaxResponseHeaderBytes: 64 << 10,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			req.Header.Del("Referer")
			switch {
			case len(via) > previewRedirects:
				return errPreviewRedirects
			case !p.allowed(req.URL):
				return errPreviewRefused
			}
			return nil
		},
	}
	return p
}

// allowed is what an address must be before its name is even looked up.
func (p *previewer) allowed(address *url.URL) bool {
	if address.Scheme != "https" || address.User != nil || address.Hostname() == "" {
		return false
	}
	if port := address.Port(); port != "" && port != "443" {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(address.Hostname(), "."))
	return !slices.ContainsFunc(p.skip, func(domain string) bool {
		return host == domain || strings.HasSuffix(host, "."+domain)
	})
}

// dialPublic looks a name up once, refuses it if any answer is not public, and dials the
// addresses it checked, so a second DNS answer cannot swap one in.
func (p *previewer) dialPublic(ctx context.Context, _, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || port != "443" {
		return nil, errPreviewRefused
	}
	ctx, cancel := context.WithTimeout(ctx, previewWait)
	defer cancel()
	found, err := p.net.lookup(ctx, host)
	if err != nil {
		return nil, err
	}
	local, err := p.net.local()
	if err != nil {
		return nil, err
	}
	for _, addr := range found {
		if !publicAddr(addr, local) {
			return nil, errPreviewRefused
		}
	}
	err = errors.New("the name has no address")
	for _, addr := range found {
		attempt, stop := context.WithTimeout(ctx, previewConnect)
		var conn net.Conn
		conn, err = p.net.dial(attempt, "tcp", netip.AddrPortFrom(addr.Unmap(), 443).String())
		stop()
		if err == nil {
			return conn, nil
		}
	}
	return nil, err
}

// preview answers from the cache, or shares one fetch among everyone asking.
func (p *previewer) preview(address string) linkPreview {
	if len(address) > previewURLBytes {
		return linkPreview{URL: address, State: previewRefused}
	}
	p.mu.Lock()
	held := p.cache[address]
	if held == nil || !held.current() {
		next := &previewLookup{done: make(chan struct{})}
		if held != nil {
			next.failures = held.failures
		}
		p.trim()
		held = next
		p.cache[address] = held
		go p.fetch(address, held)
	}
	p.mu.Unlock()
	<-held.done
	return held.preview
}

// trim makes room: stale answers first, then the oldest. p.mu is held.
func (p *previewer) trim() {
	if len(p.cache) < previewCacheMax {
		return
	}
	for address, held := range p.cache {
		if !held.current() {
			delete(p.cache, address)
		}
	}
	for len(p.cache) >= previewCacheMax {
		oldest, when := "", time.Time{}
		for address, held := range p.cache {
			select {
			case <-held.done:
				if oldest == "" || held.at.Before(when) {
					oldest, when = address, held.at
				}
			default:
			}
		}
		if oldest == "" {
			return
		}
		delete(p.cache, oldest)
	}
}

// fetch fills one lookup inside previewWait. Nothing here logs: an address is private.
func (p *previewer) fetch(address string, held *previewLookup) {
	ctx, cancel := context.WithTimeout(context.Background(), previewWait)
	defer cancel()
	held.preview = linkPreview{URL: address, State: previewUnavailable}
	asked := false
	defer func() {
		// The bytes are a stranger's, and a parser fault must not end the daemon.
		_ = recover()
		// A wait for a slot that ran out never reached the site, so it does not count.
		switch {
		case held.preview.State != previewUnavailable:
			held.failures = 0
		case asked:
			held.failures++
		}
		held.at = time.Now()
		close(held.done)
	}()
	select {
	case p.slots <- struct{}{}:
		defer func() { <-p.slots }()
		asked = true
		held.preview = p.read(ctx, address)
	case <-ctx.Done():
	}
}

func (p *previewer) get(ctx context.Context, address *url.URL, accept string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", previewAgent)
	request.Header.Set("Accept", accept)
	return p.client.Do(request)
}

func (p *previewer) read(ctx context.Context, address string) linkPreview {
	out := linkPreview{URL: address, State: previewRefused}
	parsed, err := url.Parse(address)
	if err != nil || !p.allowed(parsed) {
		return out
	}
	out.State = previewUnavailable
	reply, err := p.get(ctx, parsed, "text/html,application/xhtml+xml")
	if err != nil {
		if errors.Is(err, errPreviewRefused) {
			out.State = previewRefused
		}
		return out
	}
	defer reply.Body.Close()
	if reply.StatusCode/100 != 2 {
		return out
	}
	out.State = previewNone
	contentType := reply.Header.Get("Content-Type")
	if media, _, err := mime.ParseMediaType(contentType); err != nil || (media != "text/html" && media != "application/xhtml+xml") {
		return out
	}
	meta := readHead(reply.Body, contentType)
	title := linkText(meta.first("og:title", "twitter:title", "title"), 200)
	if title == "" {
		return out
	}
	out.State, out.Title = previewOK, title
	out.Description = linkText(meta.first("og:description", "twitter:description", "description"), 300)
	out.Site = linkText(meta.first("og:site_name"), 80)
	if picture := meta.first("og:image:secure_url", "og:image", "og:image:url", "twitter:image"); picture != "" {
		if resolved, err := reply.Request.URL.Parse(picture); err == nil {
			out.Image = p.picture(ctx, resolved)
		}
	}
	return out
}

// picture is the card's image, nil for one refused, too large or not a picture.
func (p *previewer) picture(ctx context.Context, address *url.URL) *previewImage {
	if !p.allowed(address) {
		return nil
	}
	reply, err := p.get(ctx, address, "image/png,image/jpeg,image/gif,image/webp")
	if err != nil {
		return nil
	}
	defer reply.Body.Close()
	if reply.StatusCode/100 != 2 || reply.ContentLength > previewImageBytes {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(reply.Body, previewImageBytes+1))
	if err != nil || len(data) > previewImageBytes {
		return nil
	}
	// Told from the bytes, never from what the server calls them. SVG reads as text.
	switch kind := http.DetectContentType(data); kind {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return &previewImage{Type: kind, Data: data}
	}
	return nil
}

// pageMeta is a head's title and meta tags, the first of each name.
type pageMeta map[string]string

func (m pageMeta) first(names ...string) string {
	for _, name := range names {
		if value := strings.TrimSpace(m[name]); value != "" {
			return value
		}
	}
	return ""
}

func (m pageMeta) keep(name, value string) {
	if name != "" && m[name] == "" {
		m[name] = value
	}
}

// readHead reads a page as far as </head>, or previewPageBytes of it.
func readHead(body io.Reader, contentType string) pageMeta {
	meta := pageMeta{}
	page := bufio.NewReaderSize(io.LimitReader(body, previewPageBytes), 1024)
	var text io.Reader = page
	start, _ := page.Peek(1024)
	// An unsure windows-1252 is the guess of last resort, and most such pages are UTF-8.
	if encoding, name, certain := charset.DetermineEncoding(start, contentType); certain || name != "windows-1252" {
		text = encoding.NewDecoder().Reader(page)
	}
	tokens := html.NewTokenizer(text)
	inTitle, title := false, strings.Builder{}
	for {
		switch tokens.Next() {
		case html.ErrorToken:
			meta.keep("title", title.String())
			return meta
		case html.StartTagToken, html.SelfClosingTagToken:
			name, more := tokens.TagName()
			switch atom.Lookup(name) {
			case atom.Title:
				inTitle = title.Len() == 0
			case atom.Meta:
				key, content := "", ""
				for more {
					var attribute, value []byte
					attribute, value, more = tokens.TagAttr()
					switch string(attribute) {
					case "property", "name":
						key = strings.ToLower(string(value))
					case "content":
						content = string(value)
					}
				}
				meta.keep(key, content)
			}
		case html.TextToken:
			if inTitle {
				title.Write(tokens.Text())
			}
		case html.EndTagToken:
			name, _ := tokens.TagName()
			switch atom.Lookup(name) {
			case atom.Title:
				inTitle = false
			case atom.Head:
				meta.keep("title", title.String())
				return meta
			}
		}
	}
}

// previewLink answers link_preview off the read loop, so replies may pass each other.
func (d *daemon) previewLink(cl *client, message frame) error {
	if d.previews == nil {
		return withReason(reasonNotConfigured, withExit(exitUsage, errors.New("link previews are turned off on this host")))
	}
	// A seat that has read hostile text could ask for an address carrying a secret.
	if err := d.typingRefusal(cl, "a process inside a treehouse session cannot ask for a link preview"); err != nil {
		return err
	}
	go func() {
		preview := d.previews.preview(message.URL)
		_ = cl.c.write(frame{Type: "link_preview", ID: message.ID, Preview: &preview})
	}()
	return nil
}
