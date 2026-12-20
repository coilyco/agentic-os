package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCheckHostNameMatchesTheContractShape(t *testing.T) {
	for _, good := range []string{"kai-server", "Kai's Mac", "x", strings.Repeat("x", hostNameMax), strings.Repeat("é", hostNameMax)} {
		if err := checkHostName(good); err != nil {
			t.Errorf("%q refused: %v", good, err)
		}
	}
	for _, bad := range []string{"", " padded", "padded ", "two\nlines", "tab\there", strings.Repeat("x", hostNameMax+1), strings.Repeat("é", hostNameMax+1)} {
		if checkHostName(bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// Acceptance (COI-3957): a rename on the host reaches accounts, the certificate on disk
// carries the new name, and the broker is handed it at once. Identity does not move.
func TestARenameOnTheHostReachesAccountsTheCertificateAndTheBroker(t *testing.T) {
	r := newBrokeredRig(t)
	r.b.attach(t, "c1", testOwner)
	link := r.d.treehouse.Load()
	if link == nil {
		t.Fatal("a daemon holding a certificate keeps its broker link for host_name")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// The broker hears a certificate only over a session the link already holds.
	waitFor(t, "the broker session", 10*time.Second, func() bool {
		link.mu.Lock()
		defer link.mu.Unlock()
		return link.cur != nil
	})

	if got, err := link.hostName(ctx, ""); err != nil || got != "test" {
		t.Fatalf("read: %q, %v", got, err)
	}
	select { // a read reissues too, and the broker is told
	case <-r.b.certs:
	case <-time.After(5 * time.Second):
		t.Fatal("the broker never heard of the reissued certificate")
	}
	got, err := link.hostName(ctx, "kai-server")
	if err != nil || got != "kai-server" {
		t.Fatalf("set: %q, %v", got, err)
	}
	select {
	case m := <-r.b.certs:
		if certName(m.Cert) != "kai-server" {
			t.Fatalf("the broker was handed a certificate named %q", certName(m.Cert))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the broker never heard of the renamed certificate")
	}
	onDisk, _ := os.ReadFile(filepath.Join(r.dir, "daemon.cert"))
	if certName(strings.TrimSpace(string(onDisk))) != "kai-server" {
		t.Fatal("the certificate on disk carries the new name")
	}
	identity, err := loadDaemonIdentity(ctx, link.keys, link.accounts, string(onDisk), time.Now(), false)
	if err != nil || identity != r.identity {
		t.Fatalf("a rename keeps the identity: %+v, %v", identity, err)
	}
}

// A brokered or browser client renames through accounts, not the daemon.
func TestABrokeredClientCannotRenameThroughTheDaemon(t *testing.T) {
	r := newBrokeredRig(t)
	c, welcome := r.openLocked(t, "c1")
	r.unlock(t, c, welcome.Unlock.Nonce)
	c.send(frame{Type: "host_name", ID: "n1", HostName: "stolen"})
	if reply := c.next("error"); !strings.Contains(reply.Error, "host list") {
		t.Fatalf("a brokered rename is refused with where to rename: %+v", reply)
	}
	r.a.mu.Lock()
	name := r.a.name
	r.a.mu.Unlock()
	if name != "test" {
		t.Fatalf("accounts was renamed to %q", name)
	}
}

func runHostName(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	command := newHostCommand()
	command.Writer = &out
	err := command.Run(context.Background(), append([]string{"host", "name"}, args...))
	return strings.TrimSpace(out.String()), err
}

func TestAtermHostNameSaysWhenTheDaemonIsNotEnrolled(t *testing.T) {
	t.Setenv(stateDirEnv, filepath.Join(t.TempDir(), "sessions"))
	testDaemon(t)
	if _, err := runHostName(t); err == nil || !strings.Contains(err.Error(), "treehouse treehouse enroll") {
		t.Fatalf("an unenrolled daemon says how to enroll: %v", err)
	}
	if _, err := runHostName(t, "two\nlines"); err == nil || !strings.Contains(err.Error(), "control characters") {
		t.Fatalf("a bad name is refused before the daemon is asked: %v", err)
	}
	if _, err := runHostName(t, "a", "b"); err == nil || !strings.Contains(err.Error(), "Quote") {
		t.Fatalf("two words say to quote: %v", err)
	}
}
