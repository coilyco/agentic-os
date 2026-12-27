//go:build unix

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

// Where a tool lives when the caller passes no PATH.
var fallbacks = []string{"/usr/bin", "/usr/local/bin", "/opt/homebrew/bin", "/bin"}

// realpath resolves symlinks as Python's os.path.realpath does, keeping a missing tail.
func realpath(path string) string {
	if !filepath.IsAbs(path) {
		wd, _ := os.Getwd()
		// Not Join, which would apply ".." before the links before it resolve.
		path = wd + "/" + path
	}
	resolved, hops := "/", map[string]int{}
	for rest := strings.Split(path, "/"); len(rest) > 0; {
		part := rest[0]
		rest = rest[1:]
		switch part {
		case "", ".":
			continue
		case "..":
			resolved = filepath.Dir(resolved)
			continue
		}
		next := filepath.Join(resolved, part)
		target, err := os.Readlink(next)
		// Counted per link, so one loop does not stop later links resolving.
		if err != nil || hops[next] >= 40 {
			resolved = next
			continue
		}
		hops[next]++
		if filepath.IsAbs(target) {
			resolved = "/"
		}
		rest = append(strings.Split(target, "/"), rest...)
	}
	return resolved
}

func pathParts() []string {
	return slices.DeleteFunc(strings.Split(os.Getenv("PATH"), ":"), func(p string) bool { return p == "" })
}

func executable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && syscall.Access(path, 1) == nil
}

// isUs catches a link to this binary from another dir, which would exec itself forever.
func isUs(path string) bool {
	self, err := os.Executable()
	if err != nil {
		return false
	}
	ours, err := os.Stat(self)
	theirs, other := os.Stat(path)
	return err == nil && other == nil && os.SameFile(ours, theirs)
}

func which(tool string, dirs []string) string {
	for _, dir := range dirs {
		if path := strings.TrimSuffix(dir, "/") + "/" + tool; executable(path) && !isUs(path) {
			return path
		}
	}
	return ""
}

func ourDir() string {
	self, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(realpath(self))
}

// realAfterOurs searches only past our own PATH entry, so two installs cannot find
// each other.
func realAfterOurs(tool string) string {
	ours, parts := ourDir(), pathParts()
	mine := func(p string) bool { return realpath(p) == ours }
	if at := slices.IndexFunc(parts, mine); at >= 0 {
		parts = parts[at+1:]
	}
	return which(tool, slices.DeleteFunc(parts, mine))
}

// realBesideOurs searches every PATH entry but ours, then the usual places.
func realBesideOurs(tool string) string {
	ours := ourDir()
	parts := slices.DeleteFunc(pathParts(), func(p string) bool { return realpath(p) == ours })
	if found := which(tool, parts); found != "" {
		return found
	}
	return which(tool, fallbacks)
}

// output is a command's stdout, or ok=false when it could not run or did not exit 0.
func output(path string, argv []string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path)
	cmd.Args, cmd.WaitDelay = argv, time.Second
	out, err := cmd.Output()
	return string(out), err == nil
}

func configPath(name string) string {
	home, set := os.LookupEnv("HOME")
	if !set {
		if current, err := user.Current(); err == nil {
			home = current.HomeDir
		}
	}
	return filepath.Join("/", home, ".config", "agentic-os", name)
}

type directive struct{ key, value string }

// readConfig is a config file's lines, with found=false when there is no file.
func readConfig(path string) (lines []directive, found bool, err error) {
	if _, err := os.Lstat(path); err != nil {
		return nil, false, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, true, err
	}
	if !utf8.Valid(data) {
		return nil, true, errors.New("not utf-8")
	}
	text := strings.ReplaceAll(strings.ReplaceAll(string(data), "\r\n", "\n"), "\r", "\n")
	for _, line := range strings.Split(text, "\n") {
		key, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		if value = strings.TrimSpace(value); value != "" {
			lines = append(lines, directive{key, value})
		}
	}
	return lines, true, nil
}

func orUnknown(role string) string {
	if role == "" {
		return "unknown"
	}
	return role
}
