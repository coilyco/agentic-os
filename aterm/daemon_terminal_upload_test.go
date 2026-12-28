package main

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"
)

// terminal opens a shell the rig's client is attached to, beside the seat.
func (r *imageRig) terminal(t *testing.T) string {
	t.Helper()
	t.Setenv("SHELL", "/bin/sh")
	s, err := r.d.spawnTerminal(frame{Kind: kindTerminal})
	if err != nil {
		t.Fatalf("spawn terminal: %v", err)
	}
	if _, err := r.c.request(frame{Type: "attach", Session: s.name, Rows: 24, Cols: 80}); err != nil {
		t.Fatalf("attach terminal: %v", err)
	}
	return s.name
}

func (r *imageRig) pieceTo(session, id, name string, size, offset int, data []byte) (frame, error) {
	return r.c.request(frame{Type: "file_upload", Session: session, UploadID: id, Name: name, Size: int64(size), Offset: int64(offset), Data: data})
}

// sendTo uploads data to one session in two pieces and answers the last reply.
func (r *imageRig) sendTo(t *testing.T, session, name string, data []byte) frame {
	t.Helper()
	half := len(data) / 2
	first, err := r.pieceTo(session, "", name, len(data), 0, data[:half])
	if err != nil || first.Path != "" || first.Offset != int64(half) {
		t.Fatalf("the first piece should be taken with no path: %+v, %v", first, err)
	}
	last, err := r.pieceTo(session, first.UploadID, "", 0, half, data[half:])
	if err != nil || last.Path == "" {
		t.Fatalf("the last piece should name the file: %+v, %v", last, err)
	}
	return last
}

func TestTerminalFileUploadLandsPrivateUnderItsOwnDirectory(t *testing.T) {
	r := newImageRig(t)
	shell := r.terminal(t)
	reply := r.sendTo(t, shell, "notes.txt", []byte("0123456789"))
	if reply.Session != shell {
		t.Fatalf("the reply should name the terminal: %+v", reply)
	}
	info, err := os.Stat(reply.Path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the file should exist at 0600: %v, %v", info, err)
	}
	if got, err := os.ReadFile(reply.Path); err != nil || string(got) != "0123456789" {
		t.Fatalf("the file should hold both pieces: %q, %v", got, err)
	}
	seatReply := r.sendFile(t, "seat.txt", []byte("seat"), 4)
	if filepath.Dir(reply.Path) == filepath.Dir(seatReply.Path) {
		t.Fatalf("a terminal keeps its own directory, not the seat's: %q", reply.Path)
	}
}

func TestTerminalFileUploadKeepsTheSeatRefusals(t *testing.T) {
	r := newImageRig(t)
	shell := r.terminal(t)
	expect := func(name, reason string, reply frame, err error) {
		t.Helper()
		if err == nil || reply.Reason != reason {
			t.Fatalf("%s should be %s: %+v, %v", name, reason, reply, err)
		}
	}
	reply, err := r.pieceTo(shell, "", "a", 1<<40, 0, []byte("x"))
	expect("a size over the cap", reasonTooLarge, reply, err)
	reply, err = r.pieceTo(shell, "", "a", 10, 4, []byte("x"))
	expect("a first piece past 0", reasonBadOffset, reply, err)
	reply, err = r.pieceTo(shell, "nosuchid", "", 0, 0, []byte("x"))
	expect("an unknown id", reasonUploadUnknown, reply, err)
	reply, err = r.pieceTo("terminal-nope", "", "a", 1, 0, []byte("x"))
	expect("an unattached terminal", reasonSessionUnknown, reply, err)
	if found := seatFiles(t, r); len(found) != 0 {
		t.Fatalf("a refusal writes no file: %v", found)
	}

	t.Run("a locked remote device", func(t *testing.T) {
		device := pipeClient(t, r.d, peerStanding{web: true, remote: true})
		nextFrame(t, device, "welcome")
		reply, err := device.request(frame{Type: "file_upload", Session: shell, Name: "a", Size: 1, Data: []byte("a")})
		if err == nil || reply.Reason != reasonPasskeyRequired {
			t.Fatalf("should be %s: %+v, %v", reasonPasskeyRequired, reply, err)
		}
	})
	t.Run("a process inside a seat", func(t *testing.T) {
		inside := pipeClient(t, r.d, peerStanding{pids: []int{r.d.session("scientist-evie").pid}})
		nextFrame(t, inside, "welcome")
		if _, err := inside.request(frame{Type: "attach", Session: shell, Rows: 24, Cols: 80}); err != nil {
			t.Fatalf("attach: %v", err)
		}
		reply, err := inside.request(frame{Type: "file_upload", Session: shell, Name: "a", Size: 1, Data: []byte("a")})
		if err == nil || reply.Reason != reasonSessionDescendant {
			t.Fatalf("should be %s: %+v, %v", reasonSessionDescendant, reply, err)
		}
	})
	if found := seatFiles(t, r); len(found) != 0 {
		t.Fatalf("a refused device or process writes nothing: %v", found)
	}
}

// A path the client types has nothing a shell would split or expand, whatever the
// name was. The client quotes it as well, which the vitest journey covers.
func TestTerminalFileUploadNameComesBackSafeToType(t *testing.T) {
	r := newImageRig(t)
	shell := r.terminal(t)
	reply := r.sendTo(t, shell, ".it's a $(touch x) `id`;\n name.txt", []byte("ab"))
	name := filepath.Base(reply.Path)
	if !regexp.MustCompile(`^[A-Za-z0-9._-]+$`).MatchString(name) || name[0] == '.' {
		t.Fatalf("the name should hold only safe characters: %q", name)
	}
}

func TestTerminalFilesGoWithTheTerminalAndLeaveTheSeatsAlone(t *testing.T) {
	r := newImageRig(t)
	shell := r.terminal(t)
	terminalFile := r.sendTo(t, shell, "t.txt", []byte("tt"))
	seatFile := r.sendFile(t, "s.txt", []byte("ss"), 2)

	r.d.sweepImages()
	if _, err := os.Stat(terminalFile.Path); err != nil {
		t.Fatalf("a sweep keeps a live terminal's file: %v", err)
	}

	if _, err := r.c.request(frame{Type: "close", Target: shell}); err != nil {
		t.Fatalf("close the terminal: %v", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		_, err := os.Stat(filepath.Dir(terminalFile.Path))
		if os.IsNotExist(err) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the terminal's directory should go with it: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if _, err := os.Stat(seatFile.Path); err != nil {
		t.Fatalf("the seat's upload must stay: %v", err)
	}
	reply, err := r.pieceTo(shell, "", "late.txt", 1, 0, []byte("x"))
	if err == nil || reply.Reason != reasonSessionUnknown {
		t.Fatalf("an ended terminal takes nothing more: %+v, %v", reply, err)
	}
}
