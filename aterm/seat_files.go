package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

// A client reads a few named text files of a seat's checkouts, and nothing else. The
// whole access is in references/seat-files.md (COI-5021): widening it is a decision.

const (
	// seatFilesFeature is how a client knows the daemon answers `seat_files`.
	seatFilesFeature = "seat-files"
	maxSeatFile      = 256 << 10
	// maxSeatDocs is the most docs/*.md files one checkout lists.
	maxSeatDocs     = 200
	seatFilesBudget = 5 * time.Second

	reasonNoFile     = "no_file"
	reasonSecretFile = "secret"
)

var privateKey = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY`)

// seatRepo is one checkout a seat owns, named `<owner>/<repo>` and never by its path.
type seatRepo struct {
	Repo   string     `json:"repo"`
	Branch string     `json:"branch,omitempty"`
	Files  []seatFile `json:"files,omitempty"`
	dir    string
}

type seatFile struct {
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	UpdatedAt string `json:"updated_at"`
}

// servableFile is the allowlist: AGENTS.md and README.md at the root, and docs/*.md
// one level down, with no dotfile.
func servableFile(path string) bool {
	if path == "AGENTS.md" || path == "README.md" {
		return true
	}
	name, ok := strings.CutPrefix(path, "docs/")
	return ok && strings.HasSuffix(name, ".md") && !strings.HasPrefix(name, ".") && !strings.ContainsAny(name, "/\\\x00")
}

// workingDir is where the seat's harness works now. It launches in the shared projects
// root often enough that the launch directory does not say.
func (s *ptySession) workingDir() string {
	if live := liveCwd(s.pid); live != "" {
		return live
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cwd
}

// shadowOf is the projects directory of the shadow the seat process works in, or "".
// The path says so under the default root, and the launcher's variable under any other.
func shadowOf(pid int, cwd string) string {
	if projects := shadowProjects(cwd); projects != "" {
		return projects
	}
	projects := resolved(processEnv(pid, nativeSessionProjectsEnv))
	// A variable inherited from elsewhere names a shadow the seat does not work in.
	if !filepath.IsAbs(projects) || !underRoot(resolved(cwd), projects) {
		return ""
	}
	return projects
}

func resolved(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return path
}

// processEnv is one variable of a running process, or "" where it cannot be read.
// Only Linux offers it, and nothing else of the environment is kept.
func processEnv(pid int, name string) string {
	if pid <= 0 || runtime.GOOS != "linux" {
		return ""
	}
	environ, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/environ")
	if err != nil {
		return ""
	}
	for _, entry := range bytes.Split(environ, []byte{0}) {
		if value, ok := bytes.CutPrefix(entry, []byte(name+"=")); ok {
			return string(value)
		}
	}
	return ""
}

// seatRepos are the checkouts the seat working in cwd owns, in name order: all of its
// shadow's, else the one cwd is inside.
func seatRepos(ctx context.Context, cwd, projects string) []seatRepo {
	var dirs []string
	if projects != "" {
		dirs, cwd = checkouts(projects), resolved(cwd)
	} else {
		dirs = seatCheckouts(ctx, cwd)
	}
	var repos []seatRepo
	for _, dir := range dirs {
		name := filepath.Base(filepath.Dir(dir)) + "/" + filepath.Base(dir)
		if rel, err := filepath.Rel(projects, dir); projects != "" && err == nil && rel != "." {
			name = filepath.ToSlash(rel)
		}
		branch := gitOutput(ctx, dir, "symbolic-ref", "--quiet", "--short", "HEAD")
		repos = append(repos, seatRepo{Repo: name, Branch: branch, dir: dir})
	}
	slices.SortFunc(repos, func(a, b seatRepo) int { return strings.Compare(a.Repo, b.Repo) })
	return repos
}

// regularFile stats path inside root, refusing a symlink at either step, since one
// could name a file the allowlist does not.
func regularFile(root *os.Root, path string) (os.FileInfo, bool) {
	if strings.HasPrefix(path, "docs/") {
		if docs, err := root.Lstat("docs"); err != nil || !docs.IsDir() {
			return nil, false
		}
	}
	info, err := root.Lstat(path)
	return info, err == nil && info.Mode().IsRegular()
}

func listSeatFiles(dir string) []seatFile {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil
	}
	defer root.Close()
	paths := []string{"AGENTS.md", "README.md"}
	if info, err := root.Lstat("docs"); err == nil && info.IsDir() {
		if docs, err := root.Open("docs"); err == nil {
			names, _ := docs.Readdirnames(-1)
			_ = docs.Close()
			slices.Sort(names)
			for _, name := range names {
				if path := "docs/" + name; servableFile(path) && len(paths) < maxSeatDocs+2 {
					paths = append(paths, path)
				}
			}
		}
	}
	var files []seatFile
	for _, path := range paths {
		if info, ok := regularFile(root, path); ok {
			files = append(files, seatFile{Path: path, Size: info.Size(), UpdatedAt: info.ModTime().UTC().Format(time.RFC3339)})
		}
	}
	return files
}

// readSeatFile reads one allowed file of the checkout at dir, as it is now.
func readSeatFile(dir, path string) ([]byte, os.FileInfo, error) {
	gone := withReason(reasonNoFile, fmt.Errorf("no readable file %q", path))
	if !servableFile(path) {
		return nil, nil, gone
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, nil, gone
	}
	defer root.Close()
	seen, ok := regularFile(root, path)
	if !ok {
		return nil, nil, gone
	}
	// Nonblocking, so a pipe swapped in cannot hang the connection.
	file, err := root.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, gone
	}
	defer file.Close()
	// The file opened must be the one checked, or it was swapped in between.
	info, err := file.Stat()
	if err != nil || !os.SameFile(seen, info) {
		return nil, nil, gone
	}
	data, err := io.ReadAll(io.LimitReader(file, maxSeatFile+1))
	switch {
	case err != nil:
		return nil, nil, gone
	case len(data) > maxSeatFile:
		return nil, nil, withReason(reasonTooLarge, fmt.Errorf("%q is over %d KiB", path, maxSeatFile>>10))
	case !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0:
		return nil, nil, withReason(reasonNotText, fmt.Errorf("%q is not text", path))
	case privateKey.Match(data):
		return nil, nil, withReason(reasonSecretFile, fmt.Errorf("%q holds a private key, so it is not sent", path))
	}
	return data, info, nil
}

// withoutTokens blanks what is a token by its own prefix, and says whether it did.
func withoutTokens(text string) (string, bool) {
	shown := text
	for _, shape := range issuedShapes {
		shown = shape.ReplaceAllLiteralString(shown, redacted)
	}
	return shown, shown != text
}

// seatFileSeat is the seat a file frame names, and the checkouts it owns.
func (d *daemon) seatFileSeat(ctx context.Context, message frame) (*ptySession, []seatRepo, error) {
	s, err := d.oneTarget(firstNonEmpty(message.Session, message.Target))
	if err != nil {
		return nil, nil, withReason(reasonSessionUnknown, err)
	}
	if s.kind == kindTerminal {
		return nil, nil, withReason(reasonSessionUnknown, errors.New("a terminal owns no checkout, so name a seat"))
	}
	cwd := s.workingDir()
	return s, seatRepos(ctx, cwd, shadowOf(s.pid, cwd)), nil
}

// seatFiles answers `seat_files`. It is gated as a transcript is (remoteLocked).
func (d *daemon) seatFiles(cl *client, message frame) error {
	ctx, cancel := context.WithTimeout(context.Background(), seatFilesBudget)
	defer cancel()
	s, repos, err := d.seatFileSeat(ctx, message)
	if err != nil {
		return err
	}
	for i := range repos {
		repos[i].Files = listSeatFiles(repos[i].dir)
	}
	repos = slices.DeleteFunc(repos, func(r seatRepo) bool { return len(r.Files) == 0 })
	return cl.c.write(frame{Type: "seat_files", ID: message.ID, Session: s.name, Repos: repos})
}

// seatFileRead answers `seat_file`: one file of one of the seat's checkouts, by the
// name seat_files gave it.
func (d *daemon) seatFileRead(cl *client, message frame) error {
	ctx, cancel := context.WithTimeout(context.Background(), seatFilesBudget)
	defer cancel()
	s, repos, err := d.seatFileSeat(ctx, message)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(repos, func(r seatRepo) bool { return r.Repo == message.Repo })
	if at < 0 {
		return withReason(reasonNoFile, fmt.Errorf("%s holds no checkout named %q", s.name, message.Repo))
	}
	data, info, err := readSeatFile(repos[at].dir, message.Path)
	if err != nil {
		return err
	}
	text, hidden := withoutTokens(string(data))
	return cl.c.write(frame{
		Type: "seat_file", ID: message.ID, Session: s.name, Repo: repos[at].Repo, Branch: repos[at].Branch,
		Path: message.Path, Text: text, Size: info.Size(), Redacted: hidden,
		UpdatedAt: info.ModTime().UTC().Format(time.RFC3339),
	})
}
