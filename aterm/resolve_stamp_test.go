package main

import "testing"

func TestResolveTakesTheWordsOfAStamp(t *testing.T) {
	d := &daemon{sessions: map[string]*ptySession{}}
	d.sessions["eng-platform-bright-beetle"] = &ptySession{name: "eng-platform-bright-beetle", role: "eng-platform", identity: "Bright Beetle"}
	d.sessions["prod-director-bright-beetle"] = &ptySession{name: "prod-director-bright-beetle", role: "prod-director", identity: "Bright Beetle"}
	for target, want := range map[string]string{
		"eng-platform Bright Beetle":   "eng-platform-bright-beetle",
		"prod-director Bright Beetle ": "prod-director-bright-beetle",
		"eng-platform-bright-beetle":   "eng-platform-bright-beetle",
	} {
		got := d.resolve(target)
		if len(got) != 1 || got[0].name != want {
			t.Fatalf("resolve(%q) = %v, want only %s", target, got, want)
		}
	}
	if got := d.resolve("Bright Beetle"); len(got) != 2 {
		t.Fatalf("a bare identity still names every seat that carries it, got %d", len(got))
	}
	if got := d.resolve("sysadmin Bright Beetle"); got != nil {
		t.Fatalf("a role the seat does not hold resolved to %v", got)
	}
}
