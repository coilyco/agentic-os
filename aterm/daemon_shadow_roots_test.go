package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// A server seat's shadow is made after the spawn, so no spawn variable names it.
func TestASeatHostsFromTheShadowItsLauncherLeasedAndFromNoOther(t *testing.T) {
	r := durableRig(t)
	s, _ := r.seat("scientist-evie")
	state := t.TempDir()
	t.Setenv(nativeStateEnv, state)
	const harness = 424242
	r.d.processes = func() ([]processEntry, error) {
		return []processEntry{{PID: s.pid, PPID: 1}, {PID: harness, PPID: s.pid}, {PID: 999999, PPID: 1}}, nil
	}
	shadow := func(id string, pid int, extra string) string {
		root := filepath.Join(t.TempDir(), id)
		for _, dir := range []string{"projects", "tmp", "home"} {
			if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, dir, "page.html"), []byte("<p>bare</p>"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		lease := fmt.Sprintf(`{"id":%q,"pid":%d,"session_root":%q,"session_projects":%q%s}`, id, pid, root, filepath.Join(root, "projects"), extra)
		if err := os.MkdirAll(filepath.Join(state, "leases"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(state, "leases", id+".json"), []byte(lease), 0o600); err != nil {
			t.Fatal(err)
		}
		return root
	}
	mine := shadow("aa11", harness, "")
	other := shadow("bb22", 999999, "")
	released := shadow("cc33", harness, `,"released":"2026-12-14T00:00:00Z"`)

	host := func(path string) error {
		_, err := r.call(s, frame{Type: "page_host", Title: "Bare", Path: path})
		return err
	}
	for _, dir := range []string{"projects", "tmp"} {
		if err := host(filepath.Join(mine, dir, "page.html")); err != nil {
			t.Fatalf("a page in the seat's own shadow %s: %v", dir, err)
		}
	}
	for name, path := range map[string]string{
		"the shadow's home":  filepath.Join(mine, "home", "page.html"),
		"another's shadow":   filepath.Join(other, "tmp", "page.html"),
		"a released session": filepath.Join(released, "tmp", "page.html"),
	} {
		if err := host(path); err == nil {
			t.Errorf("%s was hosted", name)
		}
	}
}
