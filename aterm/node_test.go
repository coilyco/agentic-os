package main

import "testing"

func TestNodeKeyNamesAMachine(t *testing.T) {
	named := nodeKey("birch")
	if peerNode(named) != named || named == "" {
		t.Fatalf("a named node key %q is not one a peer may send", named)
	}
	if nodeKey(" birch ") != named || nodeKey("oak") == named {
		t.Fatalf("an override should name one machine per value: %q %q", nodeKey(" birch "), nodeKey("oak"))
	}
	if read := nodeKey(""); read == named || (bootID() != "" && read == "") {
		t.Fatalf("with no override the boot id names the machine, got %q", read)
	}
}

func TestPeerNodeRefusesOtherShapes(t *testing.T) {
	for _, key := range []string{"", "birch", "abcd", "0123456789abcdef00", "0123456789abcde\n"} {
		if got := peerNode(key); got != "" {
			t.Errorf("peerNode(%q) = %q, want none", key, got)
		}
	}
}

func TestMeshMarksSeatsOnTheSameMachine(t *testing.T) {
	for _, each := range []struct {
		name, mac, pod string
		same           bool
	}{
		{"one machine", nodeKey("birch"), nodeKey("birch"), true},
		{"two machines", nodeKey("birch"), nodeKey("oak"), false},
		{"neither says", "", "", false},
	} {
		t.Run(each.name, func(t *testing.T) {
			mac, pod := meshDaemon(t, meshMacFQDN), meshDaemon(t, meshPodFQDN)
			mac.d.node, pod.d.node = each.mac, each.pod
			pod.listensBehindServe(t, deviceNamed("mac", "tag:physical"))
			mac.dials(pod)
			mac.sweep(t)
			pod.seatOn(t, "eng-platform-fast-beetle", "eng-platform", "Fast Beetle")
			mac.seatOn(t, "prod-director-polite-griffin", "prod-director", "Polite Griffin")
			eventually(t, "both ends to hold the link", func() bool { return len(pod.d.mesh.links()) == 1 })
			for _, side := range []*meshHost{mac, pod} {
				seats := side.d.remoteSeats()
				if len(seats) != 1 || seats[0].SameNode != each.same {
					t.Fatalf("%s lists %+v, want same_node %v", side.fqdn, seats, each.same)
				}
			}
		})
	}
}
