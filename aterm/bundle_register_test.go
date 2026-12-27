package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRegisterBundleForcesARecordAndReportsAFailure(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "args")
	stub := filepath.Join(dir, "lsregister")
	script := "#!/bin/sh\necho \"$@\" > '" + log + "'\n[ \"$3\" != /bad.app ]\n"
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	previous := lsregisterPath
	lsregisterPath = stub
	t.Cleanup(func() { lsregisterPath = previous })

	var out bytes.Buffer
	registerBundle(context.Background(), &out, "/good.app")
	args, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(args)); got != "-f -R /good.app" {
		t.Fatalf("lsregister args = %q", got)
	}
	if out.Len() != 0 {
		t.Fatalf("success printed %q", out.String())
	}
	registerBundle(context.Background(), &out, "/bad.app")
	if !strings.Contains(out.String(), "/bad.app") {
		t.Fatalf("failure was silent: %q", out.String())
	}
}
