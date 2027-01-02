package main

import (
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// shimRig builds pam/pam_treehouse.c against stand-in PAM headers, with a helper script
// in place of the root-owned binary, and calls it as sudo would.
type shimRig struct {
	t      *testing.T
	dir    string
	driver string
	log    string
}

func newShimRig(t *testing.T, script string, mode os.FileMode, waitMS int) *shimRig {
	t.Helper()
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("no C compiler here")
	}
	r := &shimRig{t: t, dir: t.TempDir()}
	r.log = filepath.Join(r.dir, "args")
	helper := filepath.Join(r.dir, "helper.sh")
	if err := os.WriteFile(helper, []byte(strings.ReplaceAll(script, "LOG", r.log)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(helper, mode); err != nil {
		t.Fatal(err)
	}
	r.driver = filepath.Join(r.dir, "driver")
	build := exec.Command(cc, "-Wall", "-Wextra", "-Werror", "-Ipam/testdata", "-o", r.driver, "pam/testdata/driver.c", "pam/pam_treehouse.c",
		"-DTREEHOUSE_HELPER=\""+helper+"\"", "-DTREEHOUSE_OWNER="+strconv.Itoa(os.Getuid()), "-DTREEHOUSE_WAIT_MS="+strconv.Itoa(waitMS))
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the shim did not build: %v\n%s", err, out)
	}
	return r
}

func (r *shimRig) run(who, ruser string) string {
	r.t.Helper()
	out, err := exec.Command(r.driver, who, ruser).Output()
	if err != nil {
		r.t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func TestThePamShimSucceedsOnlyWhenTheTrustedHelperExitsZero(t *testing.T) {
	const success, unavailable = "0", "9"
	me, err := user.Current()
	if err != nil || me.Uid == "0" {
		t.Skip("needs a non-root account that getpwnam knows")
	}
	for name, run := range map[string]struct {
		script string
		mode   os.FileMode
		who    string
		want   string
	}{
		"an approve":               {"#!/bin/sh\necho \"$@\" > LOG\nexit 0\n", 0o755, me.Username, success},
		"a refusal":                {"#!/bin/sh\nexit 1\n", 0o755, me.Username, unavailable},
		"an unavailable helper":    {"#!/bin/sh\nexit 2\n", 0o755, me.Username, unavailable},
		"a helper others can edit": {"#!/bin/sh\nexit 0\n", 0o775, me.Username, unavailable},
		"a name with a shell":      {"#!/bin/sh\nexit 0\n", 0o755, "kai;id", unavailable},
		"a name nobody has":        {"#!/bin/sh\nexit 0\n", 0o755, "no-such-user-treehouse", unavailable},
		"no name":                  {"#!/bin/sh\nexit 0\n", 0o755, "", unavailable},
	} {
		if got := newShimRig(t, run.script, run.mode, 75000).run(run.who, ""); got != run.want {
			t.Errorf("%s: the shim answered %s, want %s", name, got, run.want)
		}
	}
}

func TestThePamShimNamesTheInvokingUserByRuserAndNotByItsOwnUid(t *testing.T) {
	me, err := user.Current()
	if err != nil || me.Uid == "0" {
		t.Skip("needs a non-root account that getpwnam knows")
	}
	r := newShimRig(t, "#!/bin/sh\necho \"$@\" > LOG\nexit 0\n", 0o755, 75000)
	// The PAM user is the target, so it is not the invoker. ruser is.
	if got := r.run("no-such-user-treehouse", me.Username); got != "0" {
		t.Fatalf("a known ruser should be asked for: %s", got)
	}
	args, _ := os.ReadFile(r.log)
	if !strings.Contains(string(args), "--uid "+me.Uid+" ") || !strings.Contains(string(args), "--user "+me.Username+" ") {
		t.Fatalf("the helper should be told the invoker's uid and name: %q", args)
	}
	if got := r.run("root", ""); got != "9" {
		t.Fatalf("a request for root's own daemon should fall through: %s", got)
	}
}

func TestThePamShimKillsAHungHelperAndFallsThrough(t *testing.T) {
	me, err := user.Current()
	if err != nil || me.Uid == "0" {
		t.Skip("needs a non-root account that getpwnam knows")
	}
	r := newShimRig(t, "#!/bin/sh\nexec sleep 30\n", 0o755, 400)
	started := time.Now()
	if got := r.run(me.Username, ""); got != "9" {
		t.Fatalf("a hung helper should fall through: %s", got)
	}
	if took := time.Since(started); took > 5*time.Second {
		t.Fatalf("the shim waited %s on a hung helper", took)
	}
}
