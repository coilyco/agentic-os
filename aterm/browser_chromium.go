package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// browserEnv names a Chromium or Chrome binary, ahead of the places looked in.
const browserEnv = "ATERM_BROWSER"

// browserViewportEnv sets the page size of every browser the daemon starts, as
// WIDTHxHEIGHT in CSS pixels. It is read at each start and never changes mid-session.
const browserViewportEnv = "ATERM_BROWSER_VIEWPORT"

// Portrait and phone-sized by default: a person watches from a phone, and a desktop
// page scaled into a phone pane made every control tiny.
const (
	defaultViewportWidth  = 390
	defaultViewportHeight = 844
)

// browserViewport is the one place the page size is decided. A malformed or
// out-of-range override falls back to the default rather than starting a broken page.
func browserViewport() (width, height int) {
	raw := strings.ToLower(strings.TrimSpace(os.Getenv(browserViewportEnv)))
	w, h, found := strings.Cut(raw, "x")
	if found {
		var errW, errH error
		var wi, hi int
		wi, errW = strconv.Atoi(strings.TrimSpace(w))
		hi, errH = strconv.Atoi(strings.TrimSpace(h))
		if errW == nil && errH == nil && wi >= 200 && wi <= 4000 && hi >= 200 && hi <= 4000 {
			return wi, hi
		}
	}
	return defaultViewportWidth, defaultViewportHeight
}

// applyViewport pins a page to browserViewport once, at attach. --window-size cannot, as
// headless Chrome floors it at 500 wide. Not mobile: that lays a no-meta page out at 980.
func applyViewport(ctx context.Context, cdp *cdpClient, session string) error {
	width, height := browserViewport()
	_, err := cdp.call(ctx, session, "Emulation.setDeviceMetricsOverride", map[string]any{
		"width": width, "height": height, "deviceScaleFactor": 1, "mobile": false,
	})
	return err
}

// browserLink is a started browser as the daemon sees it: the CDP stream pair,
// when the process ended, and how to end it.
type browserLink struct {
	r io.Reader
	w io.Writer
	// exited closes when the browser process is gone.
	exited <-chan struct{}
	stop   func()
	// note is the reason a live browser_state carries, empty for the default.
	note string
	// stderr is the tail of what the browser wrote to its stderr, nil for a stand-in.
	stderr func() string
}

// stderrTailBytes bounds what a browser's stderr keeps. A hang is diagnosed from
// the last lines, and a long-lived browser must not grow the daemon.
const stderrTailBytes = 8 << 10

// tailBuffer keeps the last stderrTailBytes written to it.
type tailBuffer struct {
	mu   sync.Mutex
	data []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.data = append(t.data, p...)
	if over := len(t.data) - stderrTailBytes; over > 0 {
		t.data = append(t.data[:0], t.data[over:]...)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.data)
}

// browserLauncher starts a browser for one session.
type browserLauncher func(session string) (*browserLink, error)

var chromiumCandidates = []string{
	"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
	"/Applications/Chromium.app/Contents/MacOS/Chromium",
	"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "chrome",
}

// chromiumPath is the first browser found, empty when this host has none.
func chromiumPath() string {
	if named := strings.TrimSpace(os.Getenv(browserEnv)); named != "" {
		if resolved, err := exec.LookPath(named); err == nil {
			return resolved
		}
		return ""
	}
	for _, candidate := range chromiumCandidates {
		if resolved, err := exec.LookPath(candidate); err == nil {
			return resolved
		}
	}
	return ""
}

// browserEnviron is what a page-rendering process needs and no more, since the
// daemon's own environment can hold credentials a renderer has no use for.
func browserEnviron() []string {
	keep := map[string]bool{"HOME": true, "PATH": true, "TMPDIR": true, "LANG": true, "LC_ALL": true, "USER": true, "DISPLAY": true, "XDG_RUNTIME_DIR": true}
	var kept []string
	for _, entry := range os.Environ() {
		if name, _, found := strings.Cut(entry, "="); found && keep[name] {
			kept = append(kept, entry)
		}
	}
	return kept
}

// chromiumExtraArgs is nil in the shipped binary. The tests set it.
var chromiumExtraArgs []string

// launchChromium starts headless Chromium with CDP on a pipe pair, not a port.
// A role profile is released on exit or failure and never deleted.
func launchChromium(dir, session string, role browserProfile) (link *browserLink, err error) {
	release := role.release
	if release == nil {
		release = func() {}
	}
	defer func() {
		if err != nil {
			release()
		}
	}()
	binary := chromiumPath()
	if binary == "" {
		return nil, fmt.Errorf("no Chromium or Chrome on this host, set %s to one", browserEnv)
	}
	if err := ensureSocketDir(dir); err != nil {
		return nil, err
	}
	profile, throwaway := role.dir, role.dir == ""
	if throwaway {
		if profile, err = os.MkdirTemp(dir, slugify(session)+"-"); err != nil {
			return nil, err
		}
	} else if err := os.MkdirAll(profile, 0o700); err != nil {
		return nil, err
	}
	dropProfile := func() {
		if throwaway {
			_ = os.RemoveAll(profile)
		}
	}
	toBrowserR, toBrowserW, err := os.Pipe()
	if err != nil {
		dropProfile()
		return nil, err
	}
	fromBrowserR, fromBrowserW, err := os.Pipe()
	if err != nil {
		_ = toBrowserR.Close()
		_ = toBrowserW.Close()
		dropProfile()
		return nil, err
	}
	// A pipe file, not a Writer: Wait would block until every renderer holding stderr
	// exited, and a stuck helper would keep the profile claim.
	stderrR, stderrW, err := os.Pipe()
	if err != nil {
		_ = toBrowserR.Close()
		_ = toBrowserW.Close()
		_ = fromBrowserR.Close()
		_ = fromBrowserW.Close()
		dropProfile()
		return nil, err
	}
	tail := &tailBuffer{}
	width, height := browserViewport()
	args := []string{
		"--headless=new", "--remote-debugging-pipe", "--user-data-dir=" + profile,
		"--no-first-run", "--no-default-browser-check",
		fmt.Sprintf("--window-size=%d,%d", width, height),
	}
	// Chromium refuses to sandbox as root, which is how a dev-base container runs.
	if os.Geteuid() == 0 {
		args = append(args, "--no-sandbox")
	}
	args = append(args, chromiumExtraArgs...)
	command := exec.Command(binary, append(args, "about:blank")...)
	command.Env = browserEnviron()
	command.ExtraFiles = []*os.File{toBrowserR, fromBrowserW}
	command.Stderr = stderrW
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := command.Start(); err != nil {
		_ = stderrR.Close()
		_ = stderrW.Close()
		_ = toBrowserR.Close()
		_ = toBrowserW.Close()
		_ = fromBrowserR.Close()
		_ = fromBrowserW.Close()
		dropProfile()
		return nil, fmt.Errorf("start %s: %w", binary, err)
	}
	_ = toBrowserR.Close()
	_ = fromBrowserW.Close()
	_ = stderrW.Close()
	go func() {
		_, _ = io.Copy(tail, stderrR)
		_ = stderrR.Close()
	}()
	pid := command.Process.Pid
	// Written before anything else can fail, so a daemon killed outright leaves a trail.
	if err := writeBrowserRecord(dir, browserRecord{PID: pid, Session: session, Profile: profile}); err != nil {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		_ = command.Wait()
		_ = toBrowserW.Close()
		_ = fromBrowserR.Close()
		dropProfile()
		return nil, fmt.Errorf("record the browser for cleanup: %w", err)
	}
	exited := make(chan struct{})
	go func() {
		_ = command.Wait()
		_ = os.Remove(browserRecordPath(dir, pid))
		_ = toBrowserW.Close()
		dropProfile()
		release()
		close(exited)
	}()
	stop := func() {
		select {
		case <-exited:
			return
		default:
		}
		// Browser.close lets Chromium write its cookies and storage out, which
		// SIGTERM skips and which a role profile's logins depend on.
		_, _ = toBrowserW.Write([]byte(`{"id":2147483647,"method":"Browser.close"}` + "\x00"))
		select {
		case <-exited:
			return
		case <-time.After(2 * time.Second):
		}
		// The process group, since Chromium's renderers and helpers are children.
		_ = syscall.Kill(-command.Process.Pid, syscall.SIGTERM)
		select {
		case <-exited:
		case <-time.After(3 * time.Second):
			_ = syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
			<-exited
		}
	}
	return &browserLink{r: fromBrowserR, w: toBrowserW, exited: exited, stop: stop, note: role.note, stderr: tail.String}, nil
}

// browserProfileDir is where a session's throwaway profile lives, beside the
// holders and under the same 0700 directory.
func (d *daemon) browserProfileDir() string {
	if d.holdDir == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(d.holdDir), "browser")
}

// startBrowser launches through the test hook when set, else real Chromium.
func (d *daemon) startBrowser(session string) (*browserLink, error) {
	if d.browserLaunch != nil {
		return d.browserLaunch(session)
	}
	dir := d.browserProfileDir()
	if dir == "" {
		return nil, errors.New("this daemon has no directory for browser profiles")
	}
	return launchChromium(dir, session, d.chooseProfile(session))
}

// browserServed is whether welcome offers `browser`: a launcher is set or a
// browser binary exists on this host.
func (d *daemon) browserServed() bool {
	return d.browserLaunch != nil || chromiumPath() != ""
}
