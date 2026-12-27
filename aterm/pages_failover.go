package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"slices"
	"sync"
	"time"
)

// The pages host keeps replicas (treehouse-servers docs/pages-replicas.md, COI-5801), and
// its list answer names them, so a publish goes to the next one when the first is down.
// The rule is the web client's (src/lib/treehouse-pages.ts there): fail over on a network
// error or a 502, 503 or 504, never on a refusal or a 500, since that request ran. See
// references/pages-failover.md.
const (
	// pagesPrimaryRetry is how long a daemon that failed over stays on the replica that
	// answered before it asks the first server again.
	pagesPrimaryRetry = time.Minute
	// maxPagesReplicas is how many replica addresses are kept past the first server.
	maxPagesReplicas = 8
	// pagesReplicasFormat is the state file's format. It records the first server too, so a
	// list learned from one deployment is not read as another's.
	pagesReplicasFormat = "aterm.pages-replicas.v1"
	pagesReplicasName   = "pages-replicas.json"
)

// pagesReplicas is the ordered fallback list of one pages client. The zero value keeps
// the list in memory.
type pagesReplicas struct {
	// path is the state file beside the daemon's other state, empty for memory only.
	path string
	now  func() time.Time

	mu        sync.Mutex
	addresses []string
	// preferred is the address that last answered, and primaryAt when the first server is
	// tried first again.
	preferred string
	primaryAt time.Time
}

type pagesReplicasFile struct {
	Format   string   `json:"format"`
	Base     string   `json:"base"`
	Replicas []string `json:"replicas"`
}

func (r *pagesReplicas) clock() time.Time {
	if r.now != nil {
		return r.now()
	}
	return time.Now()
}

// pagesAddress is a replica address a publish token may go to: https, or http on
// loopback, an origin only. The answer comes from a host the daemon already trusts with
// its token, so this adds no trust and only keeps the list to addresses of that shape.
func pagesAddress(value string) (string, bool) {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", false
	}
	if parsed.Path != "" && parsed.Path != "/" {
		return "", false
	}
	if parsed.Scheme != "https" && !(parsed.Scheme == "http" && isLoopbackURL(value)) {
		return "", false
	}
	return parsed.Scheme + "://" + parsed.Host, true
}

// load reads the state file for the first server base. A file of another format or
// another base is ignored, since the next list answer replaces it.
func (r *pagesReplicas) load(base string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.preferred = base
	if r.path == "" {
		return
	}
	raw, err := os.ReadFile(r.path)
	if err != nil {
		return
	}
	var file pagesReplicasFile
	if json.Unmarshal(raw, &file) != nil || file.Format != pagesReplicasFormat || file.Base != base {
		return
	}
	r.addresses = r.cleaned(base, file.Replicas)
}

// cleaned keeps the addresses that have the right shape, once each, other than base.
func (r *pagesReplicas) cleaned(base string, named []string) []string {
	var out []string
	for _, each := range named {
		if address, ok := pagesAddress(each); ok && address != base && !slices.Contains(out, address) {
			out = append(out, address)
		}
	}
	if len(out) > maxPagesReplicas {
		out = out[:maxPagesReplicas]
	}
	return out
}

// learn replaces the list with what a list answer named, and keeps it on disk. An answer
// that names none clears it, as the server then runs alone.
func (r *pagesReplicas) learn(base string, named []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	next := r.cleaned(base, named)
	if slices.Equal(next, r.addresses) {
		return nil
	}
	r.addresses = next
	if r.path == "" {
		return nil
	}
	encoded, err := json.Marshal(pagesReplicasFile{Format: pagesReplicasFormat, Base: base, Replicas: next})
	if err == nil {
		err = writeFileAtomic(r.path, encoded, 0o600)
	}
	return err
}

// candidates are the addresses to try in order: the one that last answered while the
// first server is being given a rest, else the first server and then the replicas.
func (r *pagesReplicas) candidates(base string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	all := append([]string{base}, r.addresses...)
	if r.preferred == "" || r.preferred == base || !r.clock().Before(r.primaryAt) || !slices.Contains(all, r.preferred) {
		return all
	}
	return append([]string{r.preferred}, slices.DeleteFunc(all, func(each string) bool { return each == r.preferred })...)
}

// answered records the address that served a request.
func (r *pagesReplicas) answered(base, address string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.preferred = address
	if address == base {
		r.primaryAt = time.Time{}
	}
}

// unreachable records an address that did not serve. The first server and the one being
// stayed on are the two that earn a wait before they are tried first again.
func (r *pagesReplicas) unreachable(base, address string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if address == base || address == r.preferred {
		r.primaryAt = r.clock().Add(pagesPrimaryRetry)
	}
}

// pagesGatewayDown is whether a status is a gateway's answer for a server that is down.
func pagesGatewayDown(status int) bool {
	return status == http.StatusBadGateway || status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout
}
