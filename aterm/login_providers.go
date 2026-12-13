package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// The logins a daemon can run for the person, and how each CLI's own words are read.
// docs: .agents/skills/tooling-aterm-client/references/operator-logins.md (COI-4701)
type loginProvider struct {
	name, title, binary string
	// needsCode is a CLI that waits on stdin for the code the sign-in page shows.
	needsCode bool
	// hosts a sign-in link may be on. A leading dot matches subdomains.
	hosts []string
}

var loginProviders = map[string]loginProvider{
	"aws": {
		name: "aws", title: "AWS", binary: "aws",
		hosts: []string{".awsapps.com", ".amazonaws.com", ".app.aws"},
	},
	"gcloud": {
		name: "gcloud", title: "Google Cloud", binary: "gcloud", needsCode: true,
		hosts: []string{"accounts.google.com"},
	},
}

// args is the whole command line. ssoSession is the one name the AWS login takes.
func (p loginProvider) args(ssoSession string) []string {
	if p.name == "aws" {
		return []string{"sso", "login", "--use-device-code", "--no-browser", "--sso-session", ssoSession}
	}
	// One sign-in renews both the CLI's credential and the application default one.
	return []string{"auth", "login", "--no-launch-browser", "--update-adc"}
}

var (
	// Each must be followed by a newline, so a half-read link or code is not taken.
	awsFilledLink = regexp.MustCompile(`autofill the code upon loading:\s*\n(https://\S+)\r?\n`)
	awsUserCode   = regexp.MustCompile(`Then enter the code:\s*\n([A-Z0-9]{4}-[A-Z0-9]{4})\r?\n`)
	googleLink    = regexp.MustCompile(`(https://accounts\.google\.com/\S+)\r?\n`)
	// loginCodePattern is what a pasted code may hold, so nothing else reaches stdin.
	loginCodePattern = regexp.MustCompile(`^[A-Za-z0-9._~/-]{8,1000}$`)
)

// read returns the sign-in link and the code to confirm, once the output holds both.
func (p loginProvider) read(output string) (link, userCode string, ready bool) {
	if p.name == "aws" {
		found, code := awsFilledLink.FindStringSubmatch(output), awsUserCode.FindStringSubmatch(output)
		if found == nil || code == nil || !p.allows(found[1]) {
			return "", "", false
		}
		return found[1], code[1], true
	}
	found := googleLink.FindStringSubmatch(output)
	if found == nil || !p.allows(found[1]) {
		return "", "", false
	}
	return found[1], "", true
}

// allows is whether a link is one this provider signs in on, since a device opens it.
func (p loginProvider) allows(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Port() != "" {
		return false
	}
	host := parsed.Hostname()
	return slices.ContainsFunc(p.hosts, func(allowed string) bool {
		if strings.HasPrefix(allowed, ".") {
			return strings.HasSuffix(host, allowed)
		}
		return host == allowed
	})
}

var ssoSessionHeader = regexp.MustCompile(`(?m)^\s*\[sso-session\s+([A-Za-z0-9._-]+)\s*\]\s*$`)

// awsConfigPath is the file the AWS CLI itself reads.
func awsConfigPath() string {
	if path := os.Getenv("AWS_CONFIG_FILE"); path != "" {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".aws", "config")
}

// pickSSOSession is the wanted session, or the only one the config names.
func pickSSOSession(config []byte, wanted string) (string, error) {
	names := []string{}
	for _, found := range ssoSessionHeader.FindAllSubmatch(config, -1) {
		names = append(names, string(found[1]))
	}
	switch {
	case len(names) == 0:
		return "", errors.New("the AWS config names no sso-session, so there is nothing to sign in to")
	case wanted == "" && len(names) == 1:
		return names[0], nil
	case wanted == "":
		return "", fmt.Errorf("the AWS config names %s, so pass --sso-session", strings.Join(names, ", "))
	case !slices.Contains(names, wanted):
		return "", fmt.Errorf("the AWS config has no sso-session %q, it names %s", wanted, strings.Join(names, ", "))
	}
	return wanted, nil
}

var linkInLine = regexp.MustCompile(`https?://\S+`)

// loginFailure is the CLI's last words, with any link cut out of them.
func loginFailure(output string) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	line := lines[len(lines)-1]
	// gcloud's code prompt ends with no newline, so its error lands on the same line.
	if at := strings.LastIndex(line, "ERROR:"); at > 0 {
		line = line[at:]
	}
	last := cleanLine(linkInLine.ReplaceAllString(line, "(link)"), 200)
	if last == "" {
		return "the sign-in command failed and said nothing"
	}
	return "the sign-in command failed: " + last
}
