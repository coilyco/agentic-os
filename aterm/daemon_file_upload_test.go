package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func (r *imageRig) piece(id, name string, size, offset int, data []byte) (frame, error) {
	return r.c.request(frame{Type: "file_upload", Session: "scientist-evie", UploadID: id, Name: name, Size: int64(size), Offset: int64(offset), Data: data})
}

// sendFile uploads data in pieces of step bytes and answers the last reply.
func (r *imageRig) sendFile(t *testing.T, name string, data []byte, step int) frame {
	t.Helper()
	id := ""
	for offset := 0; ; offset += step {
		end := min(offset+step, len(data))
		reply, err := r.piece(id, name, len(data), offset, data[offset:end])
		if err != nil || reply.Type != "file_uploaded" || reply.Offset != int64(end) {
			t.Fatalf("the piece at %d should be taken: %+v, %v", offset, reply, err)
		}
		if end == len(data) {
			return reply
		}
		if reply.Path != "" {
			t.Fatalf("a path before the last piece: %q", reply.Path)
		}
		id = reply.UploadID
	}
}

func seatFiles(t *testing.T, r *imageRig) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(r.root, "*", "*"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestFileUploadOverOneFrameArrivesWholeAndPrivate(t *testing.T) {
	r := newImageRig(t)
	data := bytes.Repeat([]byte("0123456789"), 350_000)
	reply := r.sendFile(t, "clip.mp4", data, 1_000_000)
	written, err := os.ReadFile(reply.Path)
	if err != nil || !bytes.Equal(written, data) {
		t.Fatalf("the file should hold every piece in order: %d bytes, %v", len(written), err)
	}
	if !strings.HasSuffix(reply.Path, "-clip.mp4") || filepath.Dir(filepath.Dir(reply.Path)) != r.root {
		t.Fatalf("the path should keep the name, two levels under the root: %q", reply.Path)
	}
	info, err := os.Stat(reply.Path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the file should be 0600: %v, %v", info, err)
	}
	if log := r.log(); strings.Contains(log, "clip") || strings.Contains(log, r.root) {
		t.Fatalf("no name or path may be logged: %q", log)
	}
	if err := r.d.checkComposePaths(r.d.session("scientist-evie"), []string{reply.Path}); err != nil {
		t.Fatalf("compose should take the path: %v", err)
	}
}

func TestFileUploadTakesAnEmptyFile(t *testing.T) {
	r := newImageRig(t)
	reply := r.sendFile(t, "empty", nil, 1)
	if info, err := os.Stat(reply.Path); err != nil || info.Size() != 0 {
		t.Fatalf("an empty file should land: %v, %v", info, err)
	}
}

func TestSafeUploadName(t *testing.T) {
	long := strings.Repeat("a", 300) + ".pdf"
	for given, want := range map[string]string{
		"clip.MP4":            "clip.MP4",
		"../../etc/passwd":    "passwd",
		`C:\Users\me\a b.zip`: "a_b.zip",
		".bashrc":             "bashrc",
		"$(rm -rf ~);'x'.txt": "_rm_-rf_x_.txt",
		"résumé.pdf":          "r_sum_.pdf",
		"":                    "file",
		"...":                 "file",
		long:                  strings.Repeat("a", 116) + ".pdf",
	} {
		if got := safeUploadName(given); got != want {
			t.Errorf("%q became %q, want %q", given, got, want)
		}
	}
	if got := safeUploadName("x." + strings.Repeat("e", 300)); len(got) != maxUploadName {
		t.Errorf("an overlong extension is cut too: %d bytes", len(got))
	}
}

func TestFileUploadRefusals(t *testing.T) {
	r := newImageRig(t)
	r.d.fileMax = 100
	expect := func(name, reason string, reply frame, err error) {
		t.Helper()
		if err == nil || reply.Reason != reason {
			t.Fatalf("%s should be %s: %+v, %v", name, reason, reply, err)
		}
	}
	reply, err := r.piece("", "a", 101, 0, []byte("x"))
	expect("a declared size over the cap", reasonTooLarge, reply, err)
	reply, err = r.piece("", "a", 10, 4, []byte("x"))
	expect("a first piece past 0", reasonBadOffset, reply, err)
	reply, err = r.piece("nosuchid", "", 0, 0, []byte("x"))
	expect("an unknown id", reasonUploadUnknown, reply, err)
	reply, err = r.c.request(frame{Type: "file_upload", Session: "nobody", Name: "a", Size: 1})
	expect("an unattached seat", reasonSessionUnknown, reply, err)
	if found := seatFiles(t, r); len(found) != 0 {
		t.Fatalf("a refusal writes no file: %v", found)
	}

	first, err := r.piece("", "a", 10, 0, []byte("abcd"))
	if err != nil {
		t.Fatal(err)
	}
	reply, err = r.piece(first.UploadID, "", 0, 2, []byte("zz"))
	expect("a repeated offset", reasonBadOffset, reply, err)
	if reply, err := r.piece(first.UploadID, "", 0, 4, []byte("efgh")); err != nil || reply.Offset != 8 {
		t.Fatalf("a bad offset leaves the upload usable: %+v, %v", reply, err)
	}
	reply, err = r.piece(first.UploadID, "", 0, 8, []byte("ijk"))
	expect("a piece past the declared size", reasonTooLarge, reply, err)
	if found := seatFiles(t, r); len(found) != 0 {
		t.Fatalf("an overrun drops the partial: %v", found)
	}
}

func TestFileUploadAbortDropsThePartial(t *testing.T) {
	r := newImageRig(t)
	first, err := r.piece("", "a.zip", 10, 0, []byte("abcd"))
	if err != nil || first.UploadID == "" || first.Path != "" {
		t.Fatalf("a first piece: %+v, %v", first, err)
	}
	abort := frame{Type: "file_upload", UploadID: first.UploadID, Abort: true}
	reply, err := r.c.request(abort)
	if err != nil || reply.Type != "file_uploaded" || reply.Path != "" {
		t.Fatalf("an abort answers with no path: %+v, %v", reply, err)
	}
	if found := seatFiles(t, r); len(found) != 0 {
		t.Fatalf("the partial should be gone: %v", found)
	}
	if reply, err := r.c.request(abort); err == nil || reply.Reason != reasonUploadUnknown {
		t.Fatalf("a second abort should be %s: %+v, %v", reasonUploadUnknown, reply, err)
	}
}

func TestComposeRefusesAPartial(t *testing.T) {
	r := newImageRig(t)
	if _, err := r.piece("", "a", 10, 0, []byte("abcd")); err != nil {
		t.Fatal(err)
	}
	partials := seatFiles(t, r)
	if len(partials) == 0 {
		t.Fatal("expected a partial on disk")
	}
	if err := r.d.checkComposePaths(r.d.session("scientist-evie"), partials[:1]); err == nil {
		t.Fatal("a partial must not be composable")
	}
}

// What an unfinished upload declared counts against the budget, and the oldest
// make room for a new one, finished files and partials alike.
func TestFileUploadStaysInsideTheSeatBudget(t *testing.T) {
	r := newImageRig(t)
	r.d.imageBudget = 100
	if got := r.d.fileCap(); got != 100 {
		t.Fatalf("the cap never passes the budget, got %d", got)
	}
	done := r.sendFile(t, "done", bytes.Repeat([]byte("d"), 40), 40)
	stale, err := r.piece("", "stale", 40, 0, []byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	next := r.sendFile(t, "next", bytes.Repeat([]byte("n"), 60), 60)
	if _, err := os.Stat(done.Path); !os.IsNotExist(err) {
		t.Fatalf("the finished file should make room: %v", err)
	}
	if reply, err := r.piece(stale.UploadID, "", 0, 1, []byte("x")); err != nil || reply.Offset != 2 {
		t.Fatalf("40 reserved and 60 new fit, so the partial stays: %+v, %v", reply, err)
	}
	r.sendFile(t, "big", bytes.Repeat([]byte("b"), 90), 90)
	if reply, err := r.piece(stale.UploadID, "", 0, 2, []byte("x")); err == nil || reply.Reason != reasonUploadUnknown {
		t.Fatalf("the partial should have been dropped: %+v, %v", reply, err)
	}
	if _, err := os.Stat(next.Path); !os.IsNotExist(err) {
		t.Fatalf("the older finished file should be gone: %v", err)
	}
}

func TestSweepRemovesAPartialAnEarlierDaemonLeft(t *testing.T) {
	r := newImageRig(t)
	done := r.sendFile(t, "keep", []byte("kept"), 4)
	if _, err := r.piece("", "a", 10, 0, []byte("abcd")); err != nil {
		t.Fatal(err)
	}
	r.d.sweepImages()
	if found := seatFiles(t, r); len(found) != 1 || found[0] != done.Path {
		t.Fatalf("only the finished file should be left: %v", found)
	}
}

func TestComposedTextCallsOnlyAnImageAnImage(t *testing.T) {
	_, text := composedText("", []string{"/i/a.png", "/i/b-clip.mp4", "/i/noext"}, true)
	want := "[Attached image 1 of 3: /i/a.png] [Attached file 2 of 3: /i/b-clip.mp4] [Attached file 3 of 3: /i/noext]"
	if text != want {
		t.Fatalf("got %q, want %q", text, want)
	}
}

func TestFileUploadKeepsTheTypingGuard(t *testing.T) {
	t.Run("a locked remote device", func(t *testing.T) {
		r := newImageRig(t)
		device := pipeClient(t, r.d, peerStanding{web: true, remote: true})
		nextFrame(t, device, "welcome")
		reply, err := device.request(frame{Type: "file_upload", Session: "scientist-evie", Name: "a", Size: 1, Data: []byte("a")})
		if err == nil || reply.Reason != reasonPasskeyRequired {
			t.Fatalf("should be %s: %+v, %v", reasonPasskeyRequired, reply, err)
		}
		if found := seatFiles(t, r); len(found) != 0 {
			t.Fatalf("a refused device must write nothing: %v", found)
		}
	})
	t.Run("a process inside a session aborting another's upload", func(t *testing.T) {
		r := newImageRig(t)
		first, err := r.piece("", "a", 10, 0, []byte("abcd"))
		if err != nil {
			t.Fatal(err)
		}
		s := r.d.session("scientist-evie")
		inside := pipeClient(t, r.d, peerStanding{pids: []int{s.pid}})
		nextFrame(t, inside, "welcome")
		reply, err := inside.request(frame{Type: "file_upload", UploadID: first.UploadID, Abort: true})
		if err == nil || reply.Reason != reasonSessionDescendant {
			t.Fatalf("should be %s: %+v, %v", reasonSessionDescendant, reply, err)
		}
		if !s.holdsUpload(first.UploadID) {
			t.Fatal("the upload must survive a refused abort")
		}
	})
}

func TestWelcomeStatesTheFileCap(t *testing.T) {
	r := newImageRig(t)
	r.d.fileMax = 12345
	c := pipeClient(t, r.d, peerStanding{pids: []int{os.Getpid()}})
	welcome := nextFrame(t, c, "welcome")
	if !slices.Contains(welcome.Features, fileUploadFeature) || welcome.FileMaxBytes != 12345 || welcome.FileBudgetBytes != defaultImageBudget {
		t.Fatalf("welcome should offer %s with its cap and budget: %v, %d, %d", fileUploadFeature, welcome.Features, welcome.FileMaxBytes, welcome.FileBudgetBytes)
	}
}

// A full piece has to fit a frame, since a longer line drops the connection.
func TestFilePieceFitsAFrame(t *testing.T) {
	encoded, err := json.Marshal(frame{Type: "file_upload", ID: randomID(6), Session: strings.Repeat("a", 200), UploadID: randomID(imageRandomNameBytes), Name: strings.Repeat("\u00e9", 1000), Size: defaultFileMax, Offset: defaultFileMax, Data: make([]byte, 1_000_000)})
	if err != nil || len(encoded) > maxFrame {
		t.Fatalf("a full piece is %d bytes and maxFrame is %d: %v", len(encoded), maxFrame, err)
	}
}

// A partial nobody is writing to ages out before files finished after it.
func TestAnAbandonedPartialGoesBeforeNewerFiles(t *testing.T) {
	r := newImageRig(t)
	r.d.imageBudget = 100
	abandoned, err := r.piece("", "abandoned", 40, 0, []byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	first := r.sendFile(t, "first", bytes.Repeat([]byte("f"), 50), 50)
	second := r.sendFile(t, "second", bytes.Repeat([]byte("s"), 50), 50)
	for _, path := range []string{first.Path, second.Path} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("both files fit the budget and should stay: %v", err)
		}
	}
	if reply, err := r.piece(abandoned.UploadID, "", 0, 1, []byte("x")); err == nil || reply.Reason != reasonUploadUnknown {
		t.Fatalf("the abandoned partial should be gone: %+v, %v", reply, err)
	}
}
