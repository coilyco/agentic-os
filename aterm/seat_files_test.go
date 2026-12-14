package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// checkout is a git repo at <tmp>/acme/widgets holding files, and its path.
func checkout(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "acme", "widgets")
	for path, body := range files {
		full := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("git", "init", "-q", "-b", "main", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	return dir
}

func paths(files []seatFile) []string {
	var got []string
	for _, file := range files {
		got = append(got, file.Path)
	}
	return got
}

func TestOnlyTheNamedFilesAreServable(t *testing.T) {
	for _, path := range []string{"AGENTS.md", "README.md", "docs/a.md", "docs/FEATURES.md"} {
		if !servableFile(path) {
			t.Errorf("%q should be readable", path)
		}
	}
	for _, path := range []string{
		"", "CLAUDE.md", "agents.md", "main.go", ".env", "docs", "docs/", "docs/a.txt", "docs/.hidden.md", "docs/sub/a.md",
		"docs/../.env", "docs/..md", "../AGENTS.md", "./AGENTS.md", "/etc/passwd", "docs\\a.md", "docs/a\\..\\b.md", "docs/a.md\x00",
	} {
		if servableFile(path) {
			t.Errorf("%q should be refused", path)
		}
	}
}

func TestASymlinkNeverReadsPastTheAllowlist(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "outside.md")
	if err := os.WriteFile(outside, []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := checkout(t, map[string]string{".env": "KEY=1", "docs/real.md": "real"})
	for link, target := range map[string]string{"AGENTS.md": outside, "README.md": ".env", "docs/out.md": outside, "docs/env.md": "../.env"} {
		if err := os.Symlink(target, filepath.Join(dir, link)); err != nil {
			t.Fatal(err)
		}
	}
	if got := paths(listSeatFiles(dir)); !slices.Equal(got, []string{"docs/real.md"}) {
		t.Fatalf("listed %q, want only the real file", got)
	}
	for _, path := range []string{"AGENTS.md", "README.md", "docs/out.md", "docs/env.md"} {
		if data, _, err := readSeatFile(dir, path); reasonFor(err) != reasonNoFile {
			t.Errorf("%s read %q (%v), want %s", path, data, err, reasonNoFile)
		}
	}
	// The directory itself pointing elsewhere.
	linked := checkout(t, nil)
	if err := os.Symlink(filepath.Dir(outside), filepath.Join(linked, "docs")); err != nil {
		t.Fatal(err)
	}
	if got := listSeatFiles(linked); len(got) != 0 {
		t.Fatalf("listed %+v through a linked docs", got)
	}
	if _, _, err := readSeatFile(linked, "docs/outside.md"); reasonFor(err) != reasonNoFile {
		t.Fatalf("read through a linked docs: %v", err)
	}
}

func TestAFileThatIsTooBigOrNotTextOrAKeyIsRefused(t *testing.T) {
	dir := checkout(t, map[string]string{
		"docs/big.md": strings.Repeat("a", maxSeatFile+1), "docs/full.md": strings.Repeat("a", maxSeatFile),
		"docs/binary.md": "a\x00b", "docs/latin.md": "\xff\xfe",
		"docs/key.md": "-----BEGIN OPENSSH PRIVATE KEY-----\nabc",
	})
	for path, want := range map[string]string{
		"docs/big.md": reasonTooLarge, "docs/binary.md": reasonNotText, "docs/latin.md": reasonNotText, "docs/key.md": reasonSecretFile,
	} {
		if _, _, err := readSeatFile(dir, path); reasonFor(err) != want {
			t.Errorf("%s: %v, want %s", path, err, want)
		}
	}
	if data, _, err := readSeatFile(dir, "docs/full.md"); err != nil || len(data) != maxSeatFile {
		t.Fatalf("exactly the cap should read: %d bytes, %v", len(data), err)
	}
}

func TestOnlyAnIssuedTokenIsBlanked(t *testing.T) {
	prose := "It travels as a Bearer authentication header. secret: /acme/path/name\n"
	if shown, hidden := withoutTokens(prose); hidden || shown != prose {
		t.Fatalf("prose changed to %q", shown)
	}
	shown, hidden := withoutTokens("key ghp_0123456789abcdefgh end")
	if !hidden || shown != "key "+redacted+" end" {
		t.Fatalf("token shown as %q, %v", shown, hidden)
	}
}

func TestAClientListsAndReadsASeatsCheckout(t *testing.T) {
	testDaemon(t)
	dir := checkout(t, map[string]string{"AGENTS.md": "# Agents\n", "docs/a.md": "one", "main.go": "package main"})
	client := dialTest(t)
	if _, err := client.c.request(frame{
		Type: "spawn", Session: "eng-platform-reader", Role: "eng-platform", Identity: "Reader", Seat: "claude",
		Argv: []string{"/bin/sh", "-c", "sleep 30"}, Env: os.Environ(), Cwd: dir, Rows: 24, Cols: 80,
	}); err != nil {
		t.Fatalf("spawn: %v", err)
	}
	ask := dialTest(t)
	listed, err := ask.c.request(frame{Type: "seat_files", Session: "eng-platform-reader"})
	if err != nil || len(listed.Repos) != 1 {
		t.Fatalf("seat_files = %+v, %v", listed.Repos, err)
	}
	repo := listed.Repos[0]
	if repo.Repo != "acme/widgets" || repo.Branch != "main" || !slices.Equal(paths(repo.Files), []string{"AGENTS.md", "docs/a.md"}) {
		t.Fatalf("repo = %+v", repo)
	}
	read, err := ask.c.request(frame{Type: "seat_file", Session: "eng-platform-reader", Repo: "acme/widgets", Path: "AGENTS.md"})
	if err != nil || read.Text != "# Agents\n" || read.Branch != "main" || read.UpdatedAt == "" || read.Redacted {
		t.Fatalf("seat_file = %+v, %v", read, err)
	}
	// The current file, not a copy kept from the listing.
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if again, err := ask.c.request(frame{Type: "seat_file", Session: "eng-platform-reader", Repo: "acme/widgets", Path: "AGENTS.md"}); err != nil || again.Text != "changed" {
		t.Fatalf("reread = %q, %v", again.Text, err)
	}
	for _, message := range []frame{
		{Type: "seat_file", Session: "eng-platform-reader", Repo: "acme/widgets", Path: "main.go"},
		{Type: "seat_file", Session: "eng-platform-reader", Repo: "../acme/widgets", Path: "AGENTS.md"},
		{Type: "seat_file", Session: "eng-platform-reader", Repo: dir, Path: "AGENTS.md"},
	} {
		if reply, err := ask.c.request(message); err == nil || reply.Reason != reasonNoFile || reply.Text != "" {
			t.Errorf("%+v answered %+v, %v", message, reply, err)
		}
	}
	if reply, err := ask.c.request(frame{Type: "seat_files", Session: "nobody"}); err == nil || reply.Reason != reasonSessionUnknown {
		t.Fatalf("an unknown seat = %+v, %v", reply, err)
	}
}

// A shadow seat starts above its checkouts and owns every one, wherever the shadow
// root was put.
func TestAShadowSeatsCheckoutsAreNamedByOwnerAndRepo(t *testing.T) {
	testDaemon(t)
	projects := filepath.Join(t.TempDir(), "elsewhere", "ab12", "projects")
	for _, name := range []string{"acme/widgets", "acme/gears"} {
		dir := filepath.Join(projects, filepath.FromSlash(name))
		if out, err := exec.Command("git", "init", "-q", "-b", "main", dir).CombinedOutput(); err != nil {
			t.Fatalf("git init: %v: %s", err, out)
		}
		if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	client := dialTest(t)
	if _, err := client.c.request(frame{
		Type: "spawn", Session: "eng-platform-shadow", Role: "eng-platform", Identity: "Shadow", Seat: "claude",
		Argv: []string{"/bin/sh", "-c", "sleep 30"}, Env: append(os.Environ(), nativeSessionProjectsEnv+"="+projects),
		Cwd: projects, Rows: 24, Cols: 80,
	}); err != nil {
		t.Fatalf("spawn: %v", err)
	}
	listed, err := dialTest(t).c.request(frame{Type: "seat_files", Session: "eng-platform-shadow"})
	var names []string
	for _, repo := range listed.Repos {
		names = append(names, repo.Repo)
	}
	if err != nil || !slices.Equal(names, []string{"acme/gears", "acme/widgets"}) {
		t.Fatalf("repos = %q, %v", names, err)
	}
}

func TestAShadowVariableTheSeatDoesNotWorkUnderIsIgnored(t *testing.T) {
	t.Setenv(nativeSessionProjectsEnv, t.TempDir())
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	if got := shadowOf(cmd.Process.Pid, t.TempDir()); got != "" {
		t.Fatalf("shadowOf = %q, want none for a seat working elsewhere", got)
	}
}

func TestALockedRemoteDeviceReadsNoSeatFile(t *testing.T) {
	r := newFeedbackRig(t)
	device := pipeClient(t, r.d, peerStanding{web: true, remote: true})
	nextFrame(t, device, "welcome")
	for _, message := range []frame{
		{Type: "seat_files", Session: "any"},
		{Type: "seat_file", Session: "any", Repo: "acme/widgets", Path: "AGENTS.md"},
	} {
		if reply, err := device.request(message); err == nil || reply.Reason != reasonPasskeyRequired {
			t.Fatalf("%s from a locked device = %+v, %v", message.Type, reply, err)
		}
	}
}
