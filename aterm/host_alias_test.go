package main

import (
	"strings"
	"testing"
	"time"
)

// COI-6009: an operator's alias map lets `seat@kserv` reach a differently named host.

func TestHostAliasesParseAndRefuseAMisspelledEntry(t *testing.T) {
	got, err := parseHostAliases([]string{" KServ = kai-server-aterm ", "", "kserv=kai-server-aterm", "home=kais-macbook-pro-2"})
	if err != nil || got["kserv"] != "kai-server-aterm" || got["home"] != "kais-macbook-pro-2" || len(got) != 2 {
		t.Fatalf("parsed %v, %v, want kserv and home, lowercased and trimmed", got, err)
	}
	for _, bad := range []string{"kserv", "=host", "kserv=", "a@b=host", "kserv=ho st", "kserv=a/b"} {
		if _, err := parseHostAliases([]string{bad}); err == nil {
			t.Errorf("%q parsed, want a refusal at startup", bad)
		}
	}
	if _, err := parseHostAliases([]string{"kserv=one", "kserv=two"}); err == nil {
		t.Error("one alias for two hosts parsed, want a refusal")
	}
	if got, err := parseHostAliases(nil); err != nil || len(got) != 0 {
		t.Errorf("no aliases = %v, %v, want an empty map", got, err)
	}
}

func TestAnAliasReachesALinkedHost(t *testing.T) {
	mac, pod := linkedPair(t)
	sender, _ := mac.seatOn(t, "game-dev-whale", "game-dev", "Whale")
	_, manager := pod.seatOn(t, "prod-manager-cozy", "prod-manager", "Cozy")
	time.Sleep(1600 * time.Millisecond)

	// Without the alias the name is no host, which is the refusal COI-6009 reports.
	if _, err := mac.send(t, frame{Token: sender, Target: "prod-manager-cozy@kserv", Body: "before"}); err == nil || !strings.Contains(err.Error(), `no mesh link to "kserv"`) {
		t.Fatalf("a send to an unknown name = %v, want no mesh link", err)
	}
	mac.d.hostAliases = map[string]string{"kserv": "pod"}
	state, err := mac.send(t, frame{Token: sender, Target: "prod-manager-cozy@kserv", Body: "after"})
	if err != nil || state.State != "delivered" || state.Session != "prod-manager-cozy@pod" {
		t.Fatalf("a send through the alias = %+v, %v, want delivered on pod", state, err)
	}
	manager.until("[from game-dev Whale@mac] after")
}

func TestAnAliasForThisHostStaysLocal(t *testing.T) {
	mac, _ := linkedPair(t)
	mac.d.hostAliases = map[string]string{"home": "mac"}
	sender, _ := mac.seatOn(t, "game-dev-whale", "game-dev", "Whale")
	_, local := mac.seatOn(t, "scientist-evie", "scientist", "Evie")
	time.Sleep(1600 * time.Millisecond)

	state, err := mac.send(t, frame{Token: sender, Target: "scientist-evie@home", Body: "local through the alias"})
	if err != nil || state.State != "delivered" || state.Session != "scientist-evie" {
		t.Fatalf("a send to this host's alias = %+v, %v, want delivered to the local seat", state, err)
	}
	local.until("[from game-dev Whale] local through the alias")
}

func TestAnUnknownAliasStillRefuses(t *testing.T) {
	mac, _ := linkedPair(t)
	mac.d.hostAliases = map[string]string{"kserv": "pod", "lost": "elsewhere"}
	sender, _ := mac.seatOn(t, "game-dev-whale", "game-dev", "Whale")

	if _, err := mac.send(t, frame{Token: sender, Target: "x@nope", Body: "hi"}); err == nil || !strings.Contains(err.Error(), `no mesh link to "nope"`) || strings.Contains(err.Error(), "alias") {
		t.Fatalf("a name no alias or host holds = %v, want a plain no mesh link", err)
	}
	// An alias for a host that is not linked says which host it stood for.
	if _, err := mac.send(t, frame{Token: sender, Target: "x@lost", Body: "hi"}); err == nil || !strings.Contains(err.Error(), `"lost", an alias for "elsewhere"`) {
		t.Fatalf("an alias for an unlinked host = %v, want the refusal to name its host", err)
	}
}

func TestARealHostOutranksAnAliasOfTheSameName(t *testing.T) {
	mac, _ := linkedPair(t)
	mac.d.hostAliases = map[string]string{"pod": "mac"}
	if got := mac.d.resolveHost("pod"); got != "pod" {
		t.Fatalf("resolveHost(pod) = %q, want the linked host itself", got)
	}
	if got := mac.d.resolveHost("POD."); got != "POD." {
		t.Fatalf("resolveHost(POD.) = %q, want the linked host untouched", got)
	}
}

func TestADryRunShowsTheResolvedHostAndSendsNothing(t *testing.T) {
	mac, pod := linkedPair(t)
	mac.d.hostAliases = map[string]string{"kserv": "pod", "home": "mac", "lost": "elsewhere"}
	_, seen := pod.seatOn(t, "prod-manager-cozy", "prod-manager", "Cozy")

	for _, tc := range []struct {
		target string
		want   hostRoute
	}{
		{"prod-manager@kserv", hostRoute{Typed: "prod-manager@kserv", Host: "pod", Alias: true, Where: "linked"}},
		{"prod-manager@pod", hostRoute{Typed: "prod-manager@pod", Host: "pod", Where: "linked"}},
		{"prod-manager@home", hostRoute{Typed: "prod-manager@home", Host: "mac", Alias: true, Where: "this host"}},
		{"prod-manager", hostRoute{Typed: "prod-manager", Where: "this host"}},
	} {
		reply, err := mac.ask(t, frame{Type: "host_resolve", Target: tc.target})
		if err != nil || reply.HostRoute == nil || *reply.HostRoute != tc.want {
			t.Errorf("host_resolve %q = %+v, %v, want %+v", tc.target, reply.HostRoute, err, tc.want)
		}
	}
	if _, err := mac.ask(t, frame{Type: "host_resolve", Target: "x@lost"}); err == nil || !strings.Contains(err.Error(), `an alias for "elsewhere"`) {
		t.Errorf("host_resolve of an unlinked alias = %v, want the refusal", err)
	}
	if _, err := mac.ask(t, frame{Type: "host_resolve", Target: "x@nope"}); err == nil || !strings.Contains(err.Error(), `no mesh link to "nope"`) {
		t.Errorf("host_resolve of an unknown name = %v, want the refusal", err)
	}
	if got := describeHostRoute(hostRoute{Typed: "prod-manager@kserv", Host: "pod", Alias: true, Where: "linked"}); got != "prod-manager@kserv -> pod (alias, linked)" {
		t.Errorf("describeHostRoute = %q", got)
	}
	seen.drain(400 * time.Millisecond)
	if strings.Contains(seen.output.String(), "[from") {
		t.Errorf("a dry run reached the seat: %q", seen.output.String())
	}
}
