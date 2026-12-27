package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestSeatUserParses(t *testing.T) {
	for text, want := range map[string]string{"": "", "1001:2002": "1001:2002", "65534:65534": "65534:65534"} {
		got, err := parseSeatUser(text)
		if err != nil {
			t.Fatalf("parseSeatUser(%q): %v", text, err)
		}
		if (got == nil) != (want == "") || (got != nil && got.String() != want) {
			t.Errorf("parseSeatUser(%q) = %v, want %q", text, got, want)
		}
	}
	for _, text := range []string{"1001", "a:b", "1001:", ":2002", "1:2:3", "0:2002", "1001:0", "-1:5", "99999999999:1"} {
		if got, err := parseSeatUser(text); err == nil {
			t.Errorf("parseSeatUser(%q) = %v, want an error", text, got)
		}
	}
}

func TestSeatEnvReplacesWhatTheDaemonHad(t *testing.T) {
	seat := &seatUser{uid: 61999, gid: 61999}
	got := seat.env([]string{"A=1", "HOME=/root", "USER=root", "LOGNAME=root", "HOMEWORK=kept"})
	counts := map[string]int{}
	for _, entry := range got {
		key, value, _ := strings.Cut(entry, "=")
		counts[key]++
		if value == "/root" || value == "root" {
			t.Errorf("env kept the daemon's %s", entry)
		}
	}
	for _, key := range []string{"A", "HOME", "USER", "LOGNAME", "HOMEWORK"} {
		if counts[key] != 1 {
			t.Errorf("env has %d %s entries in %v, want 1", counts[key], key, got)
		}
	}
}

func TestSeatSocketIsShareableByTheSeatGroupOnly(t *testing.T) {
	seat := &seatUser{uid: uint32(os.Getuid()), gid: uint32(os.Getgid())}
	dir := filepath.Join(t.TempDir(), "aterm")
	if err := ensureSeatSocketDir(dir, seat); err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(dir, "daemon.sock")
	if err := os.WriteFile(socket, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := shareSocket(socket, seat); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]os.FileMode{dir: 0o750, socket: 0o660} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != want {
			t.Errorf("%s is %o, want %o", path, info.Mode().Perm(), want)
		}
		if gid := info.Sys().(*syscall.Stat_t).Gid; gid != seat.gid {
			t.Errorf("%s has group %d, want the seat's %d", path, gid, seat.gid)
		}
	}
}

// A seat that left its session tree, by daemonizing or by entering the container
// another way, still holds the seat user's uid.
func TestAPeerRunningAsTheSeatUserStandsAsASeat(t *testing.T) {
	outside := func(int) bool { return false }
	if cl := (&client{peerStanding: peerStanding{pids: []int{4242}}}); clientUnder(cl, outside) {
		t.Error("a peer outside every session with another uid stood as a seat")
	}
	if cl := (&client{peerStanding: peerStanding{pids: []int{4242}, seatUID: true}}); !clientUnder(cl, outside) {
		t.Error("a peer running as the seat user did not stand as a seat")
	}
	if cl := (&client{peerStanding: peerStanding{remote: true, seatUID: true}}); clientUnder(cl, outside) {
		t.Error("a remote device stood as a seat")
	}
}
