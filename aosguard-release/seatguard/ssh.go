//go:build unix

package main

import (
	"fmt"
	"net/netip"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The scp and sftp options that take a value, and those that change where a name leads.
var copyValue = map[string]string{"scp": "cDFiJloPSX", "sftp": "BbcDFiJloPRSsX"}

const routingFlags = "FJo"

// splitCopy is the routing options and the operands of one scp or sftp call.
func splitCopy(tool string, args []string) (routing, operands []string) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			return routing, append(operands, args[i+1:]...)
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			operands = append(operands, arg)
			continue
		}
		for pos := 1; pos < len(arg); pos++ {
			if strings.IndexByte(copyValue[tool], arg[pos]) < 0 {
				continue
			}
			value := arg[pos+1:]
			if value == "" && i+1 < len(args) {
				i++
				value = args[i]
			}
			if strings.IndexByte(routingFlags, arg[pos]) >= 0 {
				routing = append(routing, "-"+string(arg[pos]), value)
			}
			break
		}
	}
	return routing, operands
}

// uriDestination is the `[user@]host` of an scp or sftp URI, refusing a malformed one.
func uriDestination(operand string) (string, error) {
	_, rest, _ := strings.Cut(strings.NewReplacer("\t", "", "\r", "", "\n", "").Replace(operand), "://")
	netloc := rest
	if end := strings.IndexAny(rest, "/?#"); end >= 0 {
		netloc = rest[:end]
	}
	bad := fmt.Errorf("cannot read the destination in %q", operand)
	open := strings.Contains(netloc, "[")
	if open != strings.Contains(netloc, "]") {
		return "", bad
	}
	hostinfo := netloc[strings.LastIndex(netloc, "@")+1:]
	_, port, _ := strings.Cut(hostinfo, ":")
	if open {
		// Brackets hold an IPv6 host and nothing else.
		bracketed, starts := strings.CutPrefix(hostinfo, "[")
		host, after, _ := strings.Cut(bracketed, "]")
		address, err := netip.ParseAddr(host)
		if !starts || err != nil || !address.Is6() || (after != "" && after[0] != ':') {
			return "", bad
		}
		port = strings.TrimPrefix(after, ":")
	}
	if port == "" {
		return netloc, nil
	}
	number, err := strconv.ParseUint(port, 10, 16)
	if err != nil {
		return "", bad
	}
	if number == 0 {
		return netloc, nil
	}
	return netloc[:strings.LastIndex(netloc, ":")], nil
}

// copyDestination is the `[user@]host` one operand names, or "" for a local path.
func copyDestination(tool, operand string) (string, error) {
	if strings.HasPrefix(operand, "scp://") || strings.HasPrefix(operand, "sftp://") {
		return uriDestination(operand)
	}
	if strings.Contains(operand, "]:") && (strings.HasPrefix(operand, "[") || strings.Contains(operand, "@[")) {
		user, rest, _ := strings.Cut(operand, "[")
		host, _, _ := strings.Cut(rest, "]")
		return user + host, nil
	}
	if head, _, colon := strings.Cut(operand, ":"); colon && head != "" && !strings.Contains(head, "/") {
		return head, nil
	}
	// sftp takes a bare host, where scp would read it as a file.
	if tool == "sftp" {
		return operand, nil
	}
	return "", nil
}

// resolutions is one `ssh -G` argument list per destination of the call.
func resolutions(tool string, args []string) ([][]string, error) {
	if tool == "ssh" {
		return [][]string{args}, nil
	}
	routing, operands := splitCopy(tool, args)
	if tool == "sftp" && len(operands) > 1 {
		operands = operands[:1]
	}
	var calls [][]string
	for _, operand := range operands {
		destination, err := copyDestination(tool, operand)
		if err != nil {
			return nil, err
		}
		if destination != "" {
			calls = append(calls, append(slices.Clone(routing), "--", destination))
		}
	}
	return calls, nil
}

// reached is every host name ssh would use: the target and any jumps. `ssh -G`
// resolves without connecting, so aliases, URIs and `-o HostName=` answer too.
func reached(realSSH string, args []string) []string {
	out, ok := output(realSSH, append([]string{realSSH, "-G"}, args...))
	if !ok {
		return nil
	}
	var names []string
	for _, line := range strings.Split(out, "\n") {
		key, value, _ := strings.Cut(strings.TrimSuffix(line, "\r"), " ")
		switch {
		case key == "host" || key == "hostname":
			names = append(names, value)
		case key == "proxyjump" && value != "none":
			for _, hop := range strings.Split(value, ",") {
				hop = strings.TrimPrefix(hop, "ssh://")
				hop = hop[strings.LastIndex(hop, "@")+1:]
				if strings.Count(hop, ":") > 1 {
					hop = strings.Trim(hop, "[]")
				} else {
					hop, _, _ = strings.Cut(hop, ":")
				}
				names = append(names, hop)
			}
		}
	}
	return names
}

func isAddress(name string) bool {
	_, err := netip.ParseAddr(name)
	return err == nil
}

// hostPattern compiles a shell-style pattern as Python's fnmatch reads it, where
// "*" crosses every character and "[!x]" negates.
func hostPattern(pattern string) (*regexp.Regexp, error) {
	var out strings.Builder
	out.WriteString(`(?s)^(?:`)
	for i := 0; i < len(pattern); i++ {
		switch c := pattern[i]; c {
		case '*':
			out.WriteString(".*")
		case '?':
			out.WriteString(".")
		case '[':
			end := i + 1
			if end < len(pattern) && pattern[end] == '!' {
				end++
			}
			if end < len(pattern) && pattern[end] == ']' {
				end++
			}
			for end < len(pattern) && pattern[end] != ']' {
				end++
			}
			if end >= len(pattern) {
				out.WriteString(`\[`)
				continue
			}
			class := strings.NewReplacer(`\`, `\\`, `[`, `\[`).Replace(pattern[i+1 : end])
			if negated, ok := strings.CutPrefix(class, "!"); ok {
				class = "^" + negated
			} else if strings.HasPrefix(class, "^") {
				class = `\` + class
			}
			out.WriteString("[" + class + "]")
			i = end
		default:
			// Byte by byte is safe, since only ASCII punctuation is escaped.
			if c < 0x80 {
				out.WriteString(regexp.QuoteMeta(string(c)))
			} else {
				out.WriteByte(c)
			}
		}
	}
	out.WriteString(`)$`)
	return regexp.Compile(out.String())
}

// fleetHost is the first name a pattern covers, by its whole or its first label.
func fleetHost(names []string, patterns []*regexp.Regexp) (string, bool) {
	for _, name := range names {
		lowered := strings.TrimRight(strings.ToLower(name), ".")
		forms := []string{lowered}
		if !isAddress(lowered) {
			first, _, _ := strings.Cut(lowered, ".")
			forms = append(forms, first)
		}
		for _, form := range forms {
			if slices.ContainsFunc(patterns, func(p *regexp.Regexp) bool { return p.MatchString(form) }) {
				return name, true
			}
		}
	}
	return "", false
}

func sshRefusal(tool string, args []string) (string, error) {
	path := configPath("ssh-guard.txt")
	unreadable := fmt.Sprintf("the config at %s cannot be read, so no fleet host can be ruled out", path)
	lines, found, err := readConfig(path)
	if err != nil {
		// A config that is there and unreadable is a broken install, not no policy.
		return unreadable, nil
	}
	if !found {
		return "", nil
	}
	var roles []string
	var patterns []*regexp.Regexp
	message := ""
	for _, line := range lines {
		switch line.key {
		case "role":
			roles = append(roles, line.value)
		case "host":
			pattern, err := hostPattern(strings.ToLower(line.value))
			if err != nil {
				return unreadable, nil
			}
			patterns = append(patterns, pattern)
		case "message":
			message = line.value
		}
	}
	role := os.Getenv(roleEnv)
	if slices.Contains(roles, role) || len(patterns) == 0 {
		return "", nil
	}
	realSSH := realBesideOurs("ssh")
	if realSSH == "" {
		return "", nil
	}
	calls, err := resolutions(tool, args)
	if err != nil {
		return "", err
	}
	for _, call := range calls {
		if host, ok := fleetHost(reached(realSSH, call), patterns); ok {
			if message == "" {
				message = fmt.Sprintf("ssh to fleet hosts is for these roles: %s.", strings.Join(roles, ", "))
			}
			return fmt.Sprintf("%s is a fleet host and this seat's role is %s. %s", host, orUnknown(role), message), nil
		}
	}
	return "", nil
}
