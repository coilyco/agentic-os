package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// Fake values, assembled so a secret scanner does not read this file as holding one.
var fakeLinear, fakeJWT = "lin_" + "api_FAKEFAKEFAKE0123456789", "eyJ" + "hbGciOiJIUzI1NiJ9.eyJzdWIiOiJ4In0.c2lnbmF0dXJl"

func TestRedactScreenReplacesTokenShapesAndKeepsTheRest(t *testing.T) {
	cases := []struct {
		name       string
		rows, want []string
	}{
		{"linear key", []string{"key " + fakeLinear + " ok"}, []string{"key <REDACTED> ok"}},
		{"bearer", []string{"Authorization: Bearer abc123def456ghi"}, []string{"Authorization: Bearer <REDACTED>"}},
		{"jwt", []string{fakeJWT}, []string{"<REDACTED>"}},
		{"assignment", []string{"ATERM_SESSION_TOKEN=0123456789abcdef"}, []string{"ATERM_SESSION_TOKEN=<REDACTED>"}},
		{"flag", []string{"serve --api-key=0123456789 --port 80"}, []string{"serve --api-key=<REDACTED> --port 80"}},
		{"plain prose", []string{"the bearer of this key", "tokens: 305417"}, []string{"the bearer of this key", "tokens: 305417"}},
		{"wrapped in a box", []string{"│ " + fakeLinear[:14] + " │", "│ " + fakeLinear[14:] + " │"}, []string{"│ <REDACTED> │", "│ <REDACTED> │"}},
		{"a blank row ends the value", []string{"lin_" + "api_abcdefgh", "", "next"}, []string{"<REDACTED>", "", "next"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := redactScreen(c.rows); !slices.Equal(got, c.want) {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestMeshReadsAStatusOnTheOtherHostRedacted(t *testing.T) {
	mac, pod := linkedPair(t)
	directorToken, _ := mac.seatOn(t, "prod-director-griffin", "prod-director", "Griffin")
	_, manager := pod.seatOn(t, "prod-manager-cozy", "prod-manager", "Cozy")
	time.Sleep(1600 * time.Millisecond)
	if err := manager.c.write(frame{Type: "input", Session: "prod-manager-cozy", Data: []byte("planted " + fakeLinear + " here\r")}); err != nil {
		t.Fatal(err)
	}
	// cat's copy, not the terminal's echo, which redaction takes whole after TOKEN=.
	manager.until("here\r\nplanted " + fakeLinear + " here")

	status := func(host *meshHost, target string) (string, error) {
		reply, err := host.client(t).c.request(frame{Type: "status", ID: randomID(4), Token: directorToken, Target: target, Lines: 40})
		if err != nil {
			return "", err
		}
		return reply.Session + "\n" + strings.Join(reply.Status.Screen, "\n"), nil
	}
	remote, err := status(mac, "cozy@pod")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(remote, "prod-manager-cozy@pod\n") || !strings.Contains(remote, "planted <REDACTED> here") {
		t.Fatalf("a linked host's screen should be named and redacted: %q", remote)
	}
	if strings.Contains(remote, fakeLinear) || strings.Contains(remote, "FAKEFAKE") {
		t.Fatalf("the value crossed the mesh: %q", remote)
	}
	// A seat's own host reads its screen as it is.
	if local, err := status(pod, "cozy"); err != nil || !strings.Contains(local, fakeLinear) {
		t.Fatalf("a local status is not redacted: %q, %v", local, err)
	}
	if _, err := status(mac, "cozy"); err == nil || !strings.Contains(err.Error(), "name@host") {
		t.Fatalf("a bare remote name should say how to address it: %v", err)
	}
	if _, err := status(mac, "nobody@pod"); err == nil {
		t.Fatal("an unknown name on a linked host should fail")
	}
	if _, err := status(mac, "cozy@elsewhere"); err == nil || !strings.Contains(err.Error(), "Linked hosts: pod") {
		t.Fatalf("an unlinked host should say which are linked: %v", err)
	}
}
