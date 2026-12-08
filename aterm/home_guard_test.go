package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// No test reads a real home folder, since macOS can hold such an open on a prompt for
// minutes: .agents/skills/tooling-aterm-client/references/go-test-homes.md

// testHomeEnv carries the throwaway home to the daemons and holders a test starts.
const testHomeEnv = "ATERM_TEST_HOME"

// anyHome matches a path inside a home folder by shape, so a literal one fails on
// Linux CI as well as on the Mac that owns it.
var anyHome = regexp.MustCompile(`^/(Users|home)/[^/]+(/|$)`)

type homeGuard struct {
	homes   []string // the host's own, as they were before isolation
	allowed []string // what a run needs that can sit inside a home
}

func newHomeGuard(tempRoot string) homeGuard {
	var guard homeGuard
	keep := func(list *[]string, paths ...string) {
		for _, path := range paths {
			if filepath.IsAbs(path) && filepath.Clean(path) != "/" {
				*list = append(*list, filepath.Clean(path))
			}
		}
	}
	if current, err := user.Current(); err == nil {
		keep(&guard.homes, current.HomeDir)
	}
	keep(&guard.homes, os.Getenv("HOME"), os.Getenv(canonicalHomeEnv))
	if module, err := os.Getwd(); err == nil {
		keep(&guard.allowed, filepath.Dir(module)) // the checkout
	}
	keep(&guard.allowed, tempRoot, os.TempDir(), os.Getenv("GOROOT"),
		os.Getenv("RUNNER_TEMP"), os.Getenv("RUNNER_TOOL_CACHE"))
	return guard
}

func (g homeGuard) refuses(op, path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	path = filepath.Clean(path)
	for _, root := range g.allowed {
		// Resolving a symlink under an allowed root stats each of its parents.
		if within(root, path) || (op == "stat" && within(path, root)) {
			return false
		}
	}
	return anyHome.MatchString(path) || slices.ContainsFunc(g.homes, func(home string) bool { return within(home, path) })
}

// violations are the refused lines of a Go test log, each once.
func (g homeGuard) violations(log string) []string {
	var found []string
	for _, line := range strings.Split(log, "\n") {
		op, path, _ := strings.Cut(line, " ")
		if (op == "open" || op == "stat" || op == "chdir") && g.refuses(op, path) {
			found = append(found, line)
		}
	}
	slices.Sort(found)
	return slices.Compact(found)
}

// useTestHome answers the password database lookup, which ignores $HOME, and keeps a
// browser off the keychain a real home holds, without which a cookie is not kept.
func useTestHome(home string) {
	realHome = func() string { return home }
	chromiumExtraArgs = []string{"--use-mock-keychain"}
}

// isolateHome points every route to a home folder at a throwaway one: $HOME, the
// password database, PATH, and any variable naming a path inside a home.
func (g homeGuard) isolateHome(home string) error {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	for _, entry := range os.Environ() {
		name, value, _ := strings.Cut(entry, "=")
		switch {
		case name == "PATH":
			kept := slices.DeleteFunc(filepath.SplitList(value), func(dir string) bool { return g.refuses("open", dir) })
			_ = os.Setenv(name, strings.Join(kept, string(os.PathListSeparator)))
		case strings.HasPrefix(name, "AOS_NATIVE_") || g.refuses("open", value):
			_ = os.Unsetenv(name)
		}
	}
	// A seat's temp directory sits inside a session shadow, which shadow rules drop.
	_ = os.Setenv("TMPDIR", "/tmp")
	_ = os.Setenv("HOME", home)
	_ = os.Setenv(testHomeEnv, home)
	useTestHome(home)
	return nil
}

// A live run is opt-in and reads the real host on purpose.
func liveRun() bool {
	return slices.ContainsFunc(os.Environ(), func(entry string) bool {
		name, value, _ := strings.Cut(entry, "=")
		return strings.HasPrefix(name, "ATERM_LIVE_") && value != ""
	})
}

// run is m.Run under isolation, then a read of Go's own log of every path the test
// process opened or statted. A process a test starts is isolated but not logged.
func runAwayFromHome(m *testing.M, tempRoot string) int {
	if liveRun() {
		return m.Run()
	}
	guard := newHomeGuard(tempRoot)
	if err := guard.isolateHome(filepath.Join(tempRoot, "home")); err != nil {
		fmt.Fprintln(os.Stderr, "aterm tests: no throwaway home:", err)
		return 1
	}
	flag.Parse()
	if flag.Lookup("test.list").Value.String() != "" {
		return m.Run()
	}
	// go test names the log itself when it caches results, and reads it afterwards.
	logFile := flag.Lookup("test.testlogfile").Value
	if logFile.String() == "" {
		if err := logFile.Set(filepath.Join(tempRoot, "testlog.txt")); err != nil {
			fmt.Fprintln(os.Stderr, "aterm tests: no test log:", err)
			return 1
		}
	}
	code := m.Run()
	log, err := os.ReadFile(logFile.String())
	if err != nil {
		fmt.Fprintln(os.Stderr, "FAIL: aterm tests: the home folder guard cannot read the test log:", err)
		return 1
	}
	if found := guard.violations(string(log)); len(found) > 0 {
		fmt.Fprintf(os.Stderr, "FAIL: tests reached into a real home folder. Point them at t.TempDir(). "+
			"-run narrows down which one.\n  %s\n", strings.Join(found, "\n  "))
		return 1
	}
	return code
}

func TestTheHomeGuardRefusesHomesAndAllowsWhatARunNeeds(t *testing.T) {
	guard := homeGuard{homes: []string{"/srv/operator"}, allowed: []string{"/home/runner/work/repo"}}
	for _, refused := range [][2]string{
		{"open", "/Users/someone/Desktop"},
		{"stat", "/Users/someone/Applications"},
		{"chdir", "/home/someone"},
		{"open", "/srv/operator/.config"},
		{"open", "/home/runner"},
		{"open", "/home/runner/work/repo-sibling"},
		{"open", "/home/runner/work/repo/../.ssh"},
	} {
		if !guard.refuses(refused[0], refused[1]) {
			t.Errorf("%v should be refused", refused)
		}
	}
	for _, allowed := range [][2]string{
		{"open", "/home/runner/work/repo/aterm/testdata"},
		{"stat", "/home/runner"},
		{"open", "/tmp/x"},
		{"open", "testdata/x"},
		{"open", "/srv/operator-other"},
	} {
		if guard.refuses(allowed[0], allowed[1]) {
			t.Errorf("%v should be allowed", allowed)
		}
	}
	got := guard.violations("# test log\ngetenv /Users/a/b\nopen /Users/a/b\nopen /Users/a/b\nstat /tmp/c\n")
	if !slices.Equal(got, []string{"open /Users/a/b"}) {
		t.Fatalf("violations = %q", got)
	}
}

func TestTestsInheritNoRealHome(t *testing.T) {
	if liveRun() {
		t.Skip("a live run keeps the real home")
	}
	home, err := os.UserHomeDir()
	if err != nil || home != os.Getenv(testHomeEnv) || realHome() != home {
		t.Fatalf("home = %q, realHome = %q, want %q: %v", home, realHome(), os.Getenv(testHomeEnv), err)
	}
}

// The probe is named rather than pathed, since isolation drops a variable holding
// a path inside a home.
const homeProbeEnv = "ATERM_TEST_HOME_PROBE"

func TestHelperOpensAHomeFolder(t *testing.T) {
	if name := os.Getenv(homeProbeEnv); name != "" {
		_, _ = os.ReadDir(filepath.Join("/Users", name, "Desktop"))
	}
}

// The guard rests on how Go writes its test log, so a whole run proves it fails.
func TestARunThatOpensAHomeFolderFails(t *testing.T) {
	if liveRun() {
		t.Skip("a live run keeps the real home")
	}
	for _, probe := range []string{"", "aterm-guard-probe"} {
		run := exec.Command(os.Args[0], "-test.run=^TestHelperOpensAHomeFolder$")
		run.Env = append(os.Environ(), homeProbeEnv+"="+probe)
		out, err := run.CombinedOutput()
		switch {
		case probe == "" && err != nil:
			t.Fatalf("a run that touches no home must pass: %v\n%s", err, out)
		case probe != "" && (err == nil || !strings.Contains(string(out), "open /Users/aterm-guard-probe/Desktop")):
			t.Fatalf("a run that opens a home folder must fail and name it: %v\n%s", err, out)
		}
	}
}
