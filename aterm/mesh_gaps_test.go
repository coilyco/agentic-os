package main

import (
	"bytes"
	"strings"
	"testing"
)

// COI-5070: the lane note a seat set crosses the mesh and shows on `treehouse agents`.
func TestAMeshSeatCarriesItsActivityAndAgentsShowsIt(t *testing.T) {
	r := newArtifactRig(t)
	s, _ := r.seat("scientist-evie")
	s.mu.Lock()
	s.activity = "reading the soak log"
	s.mu.Unlock()
	seats := r.d.meshSeats("")
	if len(seats) != 1 || seats[0].Activity != "reading the soak log" {
		t.Fatalf("meshSeats = %+v, want the activity line carried", seats)
	}
	var out bytes.Buffer
	writeRemoteSeat(&out, meshSeat{To: "scientist-evie@ser8", Identity: "Evie", Seat: "codex", State: "idle", Activity: "reading the soak log"})
	if !strings.Contains(out.String(), "reading the soak log") {
		t.Fatalf("agents shows %q, want the remote seat's activity", out.String())
	}
}

// A role send that several directors answer goes to the alphabetically first one.
func TestARoleSendWithSeveralDirectorsPicksTheFirstByName(t *testing.T) {
	remote := []meshSeat{{Name: "prod-director-calm-griffin", Host: "ser8", To: "prod-director-calm-griffin@ser8"}}
	if got := pickCoordinator([]string{"prod-director-earnest-griffin"}, remote); got != "prod-director-calm-griffin@ser8" {
		t.Fatalf("picked %q, want the first by name even on another host", got)
	}
	if got := pickCoordinator([]string{"prod-director-merry-griffin", "prod-director-earnest-griffin"}, nil); got != "prod-director-earnest-griffin" {
		t.Fatalf("picked %q among local seats", got)
	}
	if got := pickCoordinator([]string{"prod-director-merry-griffin"}, nil); got != "" {
		t.Fatalf("one director needs no rule, picked %q", got)
	}
}

func TestSendToDirectorsDeliversToTheFirstAndOtherRolesStillRefuse(t *testing.T) {
	token, _, _ := spawnPair(t, pasteCat)
	for _, name := range []string{"prod-director-merry-griffin", "prod-director-earnest-griffin"} {
		director := dialTest(t)
		director.spawn(name, "prod-director", name, pasteCat)
		director.until("READY")
	}
	state := sendWaiting(t, token, "prod-director", "the lane note", 30)
	if state.Session != "prod-director-earnest-griffin" {
		t.Fatalf("a role send answered %+v, want prod-director-earnest-griffin", state)
	}
}

// @<the machine's own hostname> reaches the daemon the tailnet names differently.
func TestAHostResolvesByTheMachinesOwnHostname(t *testing.T) {
	d := newDaemon(t.Logf)
	peers := []tailnetPeerNode{
		{FQDN: "kai-server.tail1.ts.net", HostName: "kserv"},
		{FQDN: "kais-macbook-pro.tail1.ts.net", HostName: "kais-macbook-pro"},
	}
	d.discovery.peers = func() (string, []tailnetPeerNode, error) { return "ser8.tail1.ts.net", peers, nil }
	if got := d.hostAlias("kserv"); got != "kai-server" {
		t.Fatalf("hostAlias(kserv) = %q, want kai-server", got)
	}
	if got := d.hostAlias("kais-macbook-pro"); got != "" {
		t.Fatalf("a name the tailnet already uses needs no alias, got %q", got)
	}
	peers = append(peers, tailnetPeerNode{FQDN: "other.tail1.ts.net", HostName: "kserv"})
	if got := d.hostAlias("kserv"); got != "" {
		t.Fatalf("a hostname two peers share is ambiguous, got %q", got)
	}
}

func TestTailnetPeersKeepTheirOwnHostname(t *testing.T) {
	raw := []byte(`{"BackendState":"Running","Peer":{"k":{"DNSName":"kai-server.tail1.ts.net.","HostName":"kserv","OS":"linux","Online":true}}}`)
	peers, err := parseTailnetPeers(raw)
	if err != nil || len(peers) != 1 || peers[0].HostName != "kserv" {
		t.Fatalf("parsed %+v, %v, want HostName kserv", peers, err)
	}
}
