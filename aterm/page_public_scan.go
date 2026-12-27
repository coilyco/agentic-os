package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/netip"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// A seat hears a secret here before the owner sees a card (COI-5733). The pages server's
// own scan is the one that counts, so these rules mirror its set minus its listed terms.

const (
	findingSecret    = "secret"
	findingPersonal  = "personal"
	findingUnscanned = "unscanned"
	// maxFindings is the server's cap, and treehouse.pages.link.v1 holds the same one.
	maxFindings = 50
)

// pageFinding names a rule, file and line and never the matched text, since it is sent
// to a client and logged.
type pageFinding struct {
	Rule string `json:"rule"`
	Kind string `json:"kind"`
	File string `json:"file"`
	Line int    `json:"line"`
}

type findingRule struct {
	name string
	kind string
	re   *regexp.Regexp
	keep func(match string) bool
}

var findingRules = []findingRule{
	{name: "private key", kind: findingSecret, re: regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`)},
	{name: "AWS access key", kind: findingSecret, re: regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`)},
	{name: "GitHub token", kind: findingSecret, re: regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{50,})`)},
	{name: "provider API key", kind: findingSecret, re: regexp.MustCompile(`\bsk-(?:ant-|proj-)?[A-Za-z0-9_-]{20,}`)},
	{name: "Slack token", kind: findingSecret, re: regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}`)},
	{name: "Google API key", kind: findingSecret, re: regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}`)},
	{name: "Stripe live key", kind: findingSecret, re: regexp.MustCompile(`\b[rs]k_live_[0-9A-Za-z]{16,}`)},
	{name: "JSON web token", kind: findingSecret, re: regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`)},
	{name: "bearer credential", kind: findingSecret, re: regexp.MustCompile(`(?i)\bauthorization:\s*bearer\s+[A-Za-z0-9._~+/=-]{20,}`)},

	{name: "email address", kind: findingPersonal, re: regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.([A-Za-z]{2,})`), keep: findingRealTLD},
	{name: "phone number", kind: findingPersonal, re: regexp.MustCompile(`(?:\+\d{1,3}[ .-])?\(?\b\d{3}\)?[ .-]\d{3}[ .-]\d{4}\b`)},
	{name: "IP address", kind: findingPersonal, re: regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`), keep: findingPublicIP},
	{name: "tailnet name", kind: findingPersonal, re: regexp.MustCompile(`(?i)\b[a-z0-9-]+(?:\.[a-z0-9-]+)*\.ts\.net\b`)},
	{name: "home directory path", kind: findingPersonal, re: regexp.MustCompile(`(?:/home/|/Users/)[A-Za-z0-9._-]+|\b[A-Za-z]:\\Users\\[A-Za-z0-9._ -]+`)},
	{name: "parameter store path", kind: findingPersonal, re: regexp.MustCompile(`(?i)arn:aws:ssm:|\bssm\b[^\n]{0,60}?\s/[A-Za-z0-9_.-]+/[A-Za-z0-9_./-]+`)},
}

var notTLD = map[string]bool{"png": true, "jpg": true, "jpeg": true, "gif": true, "webp": true, "svg": true, "css": true, "js": true, "html": true, "json": true}

func findingRealTLD(match string) bool {
	i := strings.LastIndexByte(match, '.')
	return i >= 0 && !notTLD[strings.ToLower(match[i+1:])]
}

func findingPublicIP(match string) bool {
	a, err := netip.ParseAddr(match)
	if err != nil {
		return false
	}
	return !(a.IsLoopback() || a.IsPrivate() || a.IsUnspecified() || a.IsLinkLocalUnicast() || a.IsMulticast())
}

var scannedExt = map[string]bool{".html": true, ".htm": true, ".css": true, ".js": true, ".json": true, ".svg": true, ".txt": true}

// scanPageFiles returns the findings for files, secrets first, capped like the server.
func scanPageFiles(files []pageFile) []pageFinding {
	var found []pageFinding
	for _, f := range files {
		if !scannedExt[strings.ToLower(path.Ext(f.path))] {
			found = append(found, pageFinding{Rule: "file not scanned", Kind: findingUnscanned, File: f.path})
			continue
		}
		for i, line := range bytes.Split(f.data, []byte("\n")) {
			found = append(found, scanFindingLine(string(line), f.path, i+1)...)
		}
	}
	rank := map[string]int{findingSecret: 0, findingPersonal: 1, findingUnscanned: 2}
	sort.SliceStable(found, func(i, j int) bool { return rank[found[i].Kind] < rank[found[j].Kind] })
	seen := map[pageFinding]bool{}
	out := found[:0]
	for _, f := range found {
		if !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	if len(out) > maxFindings {
		out = out[:maxFindings]
	}
	return out
}

func scanFindingLine(line, file string, n int) []pageFinding {
	var out []pageFinding
	for _, r := range findingRules {
		for _, m := range r.re.FindAllString(line, -1) {
			if r.keep == nil || r.keep(m) {
				out = append(out, pageFinding{Rule: r.name, Kind: r.kind, File: file, Line: n})
				break
			}
		}
	}
	return out
}

func hasFinding(found []pageFinding, kind string) bool {
	for _, f := range found {
		if f.Kind == kind {
			return true
		}
	}
	return false
}

// pageDigest is the server's digest of a copy (pages/internal/server measure). It walks
// by directory, so a/b comes before a.js, which a plain string sort would not match.
func pageDigest(files []pageFile) string {
	ordered := append([]pageFile(nil), files...)
	sort.SliceStable(ordered, func(i, j int) bool {
		a, b := strings.Split(ordered[i].path, "/"), strings.Split(ordered[j].path, "/")
		for k := 0; k < len(a) && k < len(b); k++ {
			if a[k] != b[k] {
				return a[k] < b[k]
			}
		}
		return len(a) < len(b)
	})
	h := sha256.New()
	for _, f := range ordered {
		h.Write([]byte(f.path + "\x00" + strconv.Itoa(len(f.data)) + "\x00"))
		h.Write(f.data)
	}
	return hex.EncodeToString(h.Sum(nil))
}
