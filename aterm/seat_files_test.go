package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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

func TestOnlyAgentsMdIsReadable(t *testing.T) {
	dir := checkout(t, map[string]string{"AGENTS.md": "rules", "README.md": "r", "CLAUDE.md": "c", "docs/a.md": "d", ".env": "KEY=1"})
	if got := paths(listSeatFiles(dir)); !slices.Equal(got, []string{"AGENTS.md"}) {
		t.Fatalf("listed %q", got)
	}
	for _, path := range []string{
		"", "README.md", "CLAUDE.md", "agents.md", "docs/a.md", ".env", "./AGENTS.md", "../widgets/AGENTS.md",
		"docs/../AGENTS.md", "AGENTS.md\x00", "/etc/passwd",
	} {
		if data, _, err := readSeatFile(dir, path); reasonFor(err) != reasonNoFile {
			t.Errorf("%q read %q (%v), want %s", path, data, err, reasonNoFile)
		}
	}
}

func TestASymlinkNeverReadsPastTheAllowlist(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "outside.md")
	if err := os.WriteFile(outside, []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{outside, ".env"} {
		dir := checkout(t, map[string]string{".env": "KEY=1"})
		if err := os.Symlink(target, filepath.Join(dir, "AGENTS.md")); err != nil {
			t.Fatal(err)
		}
		if got := listSeatFiles(dir); len(got) != 0 {
			t.Fatalf("listed %+v for a link to %s", got, target)
		}
		if data, _, err := readSeatFile(dir, "AGENTS.md"); reasonFor(err) != reasonNoFile {
			t.Errorf("a link to %s read %q (%v), want %s", target, data, err, reasonNoFile)
		}
	}
}

func TestAFileThatIsTooBigOrNotTextOrAKeyIsRefused(t *testing.T) {
	for want, body := range map[string]string{
		reasonTooLarge: strings.Repeat("a", maxSeatFile+1), reasonNotText: "a\x00b",
		reasonSecretFile: "-----BEGIN OPENSSH PRIVATE KEY-----\nabc",
	} {
		if _, _, err := readSeatFile(checkout(t, map[string]string{"AGENTS.md": body}), "AGENTS.md"); reasonFor(err) != want {
			t.Errorf("%v, want %s", err, want)
		}
	}
	for _, body := range []string{"\xff\xfe", strings.Repeat("a", maxSeatFile)} {
		data, _, err := readSeatFile(checkout(t, map[string]string{"AGENTS.md": body}), "AGENTS.md")
		if valid := len(body) == maxSeatFile; valid != (err == nil && len(data) == maxSeatFile) || (!valid && reasonFor(err) != reasonNotText) {
			t.Errorf("%d bytes: read %d, %v", len(body), len(data), err)
		}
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
	dir := checkout(t, map[string]string{"AGENTS.md": "# Agents\n", "README.md": "readme", "docs/a.md": "one"})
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
	if repo.Repo != "acme/widgets" || repo.Branch != "main" || !slices.Equal(paths(repo.Files), []string{"AGENTS.md"}) {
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
		{Type: "seat_file", Session: "eng-platform-reader", Repo: "acme/widgets", Path: "README.md"},
		{Type: "seat_file", Session: "eng-platform-reader", Repo: "acme/widgets", Path: "docs/a.md"},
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
	// Elsewhere the shadow is found from the cwd alone: see seat_work_test.go.
	if runtime.GOOS != "linux" {
		t.Skip("only Linux offers another process's environment")
	}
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
