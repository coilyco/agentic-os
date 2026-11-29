package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestTheOldNameRunsAndSaysItIsTheOldName(t *testing.T) {
	t.Setenv(execHopEnv, "")
	for _, argv0 := range []string{"aterm", "/opt/homebrew/bin/aterm"} {
		var stderr bytes.Buffer
		aliasNote(argv0, &stderr)
		if !strings.Contains(stderr.String(), "old name of `treehouse`") {
			t.Errorf("%s should print the alias note, got %q", argv0, stderr.String())
		}
	}
	for _, argv0 := range []string{"treehouse", "/opt/homebrew/Cellar/aos/1/Treehouse.app/Contents/MacOS/treehouse"} {
		var stderr bytes.Buffer
		aliasNote(argv0, &stderr)
		if stderr.Len() != 0 {
			t.Errorf("%s is the current name and should print nothing, got %q", argv0, stderr.String())
		}
	}
}

func TestTheFarSideOfTheExecHopStaysQuietUnderTheOldName(t *testing.T) {
	t.Setenv(execHopEnv, "1")
	var stderr bytes.Buffer
	aliasNote("aterm", &stderr)
	if stderr.Len() != 0 {
		t.Fatalf("the hop ran aterm for a caller who typed treehouse, so it should say nothing: %q", stderr.String())
	}
}

func TestTheCommandIsNamedTreehouse(t *testing.T) {
	if name := newCommand(systemDeps()).Name; name != "treehouse" {
		t.Fatalf("the command is %q", name)
	}
}
