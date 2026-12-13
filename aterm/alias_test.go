package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestOnlyAnOldNameSomebodyElseTypedCountsAsAnAliasCall(t *testing.T) {
	t.Setenv(execHopEnv, "")
	t.Setenv(selfCallEnv, "")
	for argv0, want := range map[string]string{
		"aterm":                   "aterm",
		"/opt/homebrew/bin/aterm": "aterm",
		"treehouse":               "treehouse",
		"/opt/homebrew/Cellar/aos/1/Treehouse.app/Contents/MacOS/treehouse": "treehouse",
		"treectl":                   "",
		"/opt/homebrew/bin/treectl": "",
	} {
		if got := calledByAlias(argv0); got != want {
			t.Errorf("calledByAlias(%q) = %q, want %q", argv0, got, want)
		}
	}
	for _, marker := range []string{execHopEnv, selfCallEnv} {
		t.Setenv(marker, "1")
		if got := calledByAlias("aterm"); got != "" {
			t.Errorf("with %s set, nobody typed the name, got %q", marker, got)
		}
		t.Setenv(marker, "")
	}
}

func TestAnAliasCallIsLoggedByVerbWithoutItsArguments(t *testing.T) {
	t.Setenv(execHopEnv, "")
	t.Setenv(selfCallEnv, "")
	t.Setenv(sessionNameEnv, "eng-platform-beetle")
	log := filepath.Join(t.TempDir(), "state", "alias-calls.log")
	var stderr bytes.Buffer
	noteAlias([]string{"/opt/homebrew/bin/aterm", "send", "prod-director", "secret body"}, log, &stderr)
	noteAlias([]string{"treehouse", "--task-title=secret title"}, log, &stderr)
	noteAlias([]string{"treectl", "send"}, log, &stderr)

	raw, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("want one line per old-name call, got %q", raw)
	}
	for _, want := range []string{"alias=aterm", `verb="send"`, `session="eng-platform-beetle"`, `argv0="/opt/homebrew/bin/aterm"`} {
		if !strings.Contains(lines[0], want) {
			t.Errorf("line lacks %s: %s", want, lines[0])
		}
	}
	if !strings.Contains(lines[1], "alias=treehouse") || !strings.Contains(lines[1], `verb="--task-title"`) {
		t.Errorf("treehouse call logged wrong: %s", lines[1])
	}
	if strings.Contains(string(raw), "secret") {
		t.Errorf("the log must not carry arguments: %s", raw)
	}
	if got := strings.Count(stderr.String(), "Run `treectl` instead."); got != 1 || !strings.Contains(stderr.String(), aliasEnd) {
		t.Errorf("only the aterm call prints the note with the end date, got %q", stderr.String())
	}
}

func TestTheMarkersDoNotReachChildProcesses(t *testing.T) {
	t.Setenv(execHopEnv, "1")
	t.Setenv(selfCallEnv, "1")
	noteAlias([]string{"aterm"}, filepath.Join(t.TempDir(), "log"), &bytes.Buffer{})
	for _, marker := range []string{execHopEnv, selfCallEnv} {
		if _, set := os.LookupEnv(marker); set {
			t.Errorf("%s is still set", marker)
		}
	}
}

func TestTheBinaryLaunchingItselfIsMarked(t *testing.T) {
	if env := selfCommand("/opt/homebrew/bin/aterm", "daemon").Env; !slices.Contains(env, selfCallEnv+"=1") {
		t.Fatal("a self launch must carry the marker")
	}
}

func TestTheCommandIsNamedTreectl(t *testing.T) {
	if name := newCommand(systemDeps()).Name; name != commandName {
		t.Fatalf("the command is %q", name)
	}
}
