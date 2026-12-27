package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProbeFolderReadsOnePlainFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := probeFolder("Desktop", dir, time.Second); got.Status != folderAllowed {
		t.Fatalf("a readable folder is allowed, got %+v", got)
	}
}

func TestProbeFolderAllowsAnEmptyFolder(t *testing.T) {
	if got := probeFolder("Desktop", t.TempDir(), time.Second); got.Status != folderAllowed {
		t.Fatalf("an empty folder lists fine, got %+v", got)
	}
}

func TestProbeFolderReportsAMissingFolder(t *testing.T) {
	got := probeFolder("Documents", filepath.Join(t.TempDir(), "absent"), time.Second)
	if got.Status != folderMissing {
		t.Fatalf("an absent folder is missing, not denied: %+v", got)
	}
}

func TestProbeFolderReportsADeniedFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a mode 000 file")
	}
	dir := t.TempDir()
	locked := filepath.Join(dir, "locked")
	if err := os.WriteFile(locked, []byte("x"), 0o000); err != nil {
		t.Fatal(err)
	}
	got := probeFolder("Downloads", dir, time.Second)
	if got.Status != folderDenied || !strings.Contains(got.Detail, "permission denied") {
		t.Fatalf("an unreadable file is denied with the OS reason: %+v", got)
	}
}

func TestBundleOfResolvesTheHomebrewLinkToTheApp(t *testing.T) {
	root := t.TempDir()
	macos := filepath.Join(root, "Cellar", "aos", "1.0", "Treehouse.app", "Contents", "MacOS")
	if err := os.MkdirAll(macos, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(macos, "treehouse")
	if err := os.WriteFile(exe, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "bin-treehouse")
	if err := os.Symlink(exe, link); err != nil {
		t.Fatal(err)
	}
	got, err := bundleOf(link)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(filepath.Join(root, "Cellar", "aos", "1.0", "Treehouse.app"))
	if got != want {
		t.Fatalf("bundle %q, want %q", got, want)
	}
}

func TestBundleOfRefusesABareBinary(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "treehouse")
	if err := os.WriteFile(exe, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := bundleOf(exe); err == nil {
		t.Fatal("a binary outside a bundle has no app to ask for")
	}
}

func TestForegroundArgsStartANewInstanceAndWait(t *testing.T) {
	args := strings.Join(foregroundArgs("/x/Treehouse.app", "/r.json"), " ")
	for _, want := range []string{"-n", "-W", "-a /x/Treehouse.app", "--args grant-folders --here --result /r.json"} {
		if !strings.Contains(args, want) {
			t.Fatalf("%q missing from %q", want, args)
		}
	}
}

func TestRenderNamesTheResetForEachDeniedFolder(t *testing.T) {
	var out bytes.Buffer
	ok := renderFolderResults(&out, []folderResult{
		{Folder: "Desktop", Status: folderAllowed},
		{Folder: "Documents", Status: folderDenied, Detail: "operation not permitted"},
	})
	text := out.String()
	if ok {
		t.Fatal("a denied folder fails the run")
	}
	if !strings.Contains(text, "tccutil reset SystemPolicyDocumentsFolder dev.coilyco.treehouse") ||
		strings.Contains(text, "SystemPolicyDesktopFolder") {
		t.Fatalf("only the denied folder is reset:\n%s", text)
	}
}

func TestRenderIsQuietAboutResetsWhenAllAreAllowed(t *testing.T) {
	var out bytes.Buffer
	if !renderFolderResults(&out, []folderResult{{Folder: "Desktop", Status: folderAllowed}}) || strings.Contains(out.String(), "tccutil") {
		t.Fatalf("an allowed run prints no reset:\n%s", out.String())
	}
}
