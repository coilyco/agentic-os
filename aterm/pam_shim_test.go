package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// shimRun builds pam/pam_treehouse.c against stand-in PAM headers and calls it as sudo
// would, with a helper script in place of the root-owned binary.
func shimRun(t *testing.T, helper string, mode os.FileMode, user string) string {
	t.Helper()
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("no C compiler here")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "helper.sh")
	if err := os.WriteFile(path, []byte(helper), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	driver := filepath.Join(dir, "driver")
	build := exec.Command(cc, "-Wall", "-Wextra", "-Werror", "-Ipam/testdata", "-o", driver, "pam/testdata/driver.c", "pam/pam_treehouse.c",
		"-DTREEHOUSE_HELPER=\""+path+"\"", "-DTREEHOUSE_OWNER="+strconv.Itoa(os.Getuid()))
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the shim did not build: %v\n%s", err, out)
	}
	out, err := exec.Command(driver, user).Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func TestThePamShimSucceedsOnlyWhenTheTrustedHelperExitsZero(t *testing.T) {
	const success, unavailable = "0", "9"
	for name, run := range map[string]struct {
		script string
		mode   os.FileMode
		user   string
		want   string
	}{
		"an approve":               {"#!/bin/sh\nexit 0\n", 0o755, "kai", success},
		"a refusal":                {"#!/bin/sh\nexit 1\n", 0o755, "kai", unavailable},
		"an unavailable helper":    {"#!/bin/sh\nexit 2\n", 0o755, "kai", unavailable},
		"a helper others can edit": {"#!/bin/sh\nexit 0\n", 0o775, "kai", unavailable},
		"a name with a shell":      {"#!/bin/sh\nexit 0\n", 0o755, "kai;id", unavailable},
		"no name":                  {"#!/bin/sh\nexit 0\n", 0o755, "", unavailable},
	} {
		if got := shimRun(t, run.script, run.mode, run.user); got != run.want {
			t.Errorf("%s: the shim answered %s, want %s", name, got, run.want)
		}
	}
}
