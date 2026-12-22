package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
)

// protectedFolders are the home folders macOS keeps behind a Files and Folders
// grant. The tccutil service name is what a stale Don't Allow is reset by.
var protectedFolders = []struct{ name, service string }{
	{"Desktop", "SystemPolicyDesktopFolder"},
	{"Documents", "SystemPolicyDocumentsFolder"},
	{"Downloads", "SystemPolicyDownloadsFolder"},
}

const (
	folderAllowed  = "allowed"
	folderDenied   = "denied"
	folderNoAnswer = "no answer"
	folderMissing  = "missing"

	// A prompt waits for a person, so the wait is per folder and long.
	folderAnswerWait = 5 * time.Minute
)

type folderResult struct {
	Folder string `json:"folder"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// probeFolder lists a folder and reads one byte of its first plain file. A read stuck
// behind an alert returns "no answer" and leaves its goroutine to the process exit.
func probeFolder(name, path string, wait time.Duration) folderResult {
	done := make(chan folderResult, 1)
	go func() {
		entries, err := os.ReadDir(path)
		if err != nil {
			done <- classifyFolderError(name, err)
			return
		}
		for _, entry := range entries {
			if !entry.Type().IsRegular() {
				continue
			}
			file, err := os.Open(filepath.Join(path, entry.Name()))
			if err != nil {
				done <- classifyFolderError(name, err)
				return
			}
			_, err = file.Read(make([]byte, 1))
			_ = file.Close()
			if err != nil && !errors.Is(err, io.EOF) {
				done <- classifyFolderError(name, err)
				return
			}
			break
		}
		done <- folderResult{Folder: name, Status: folderAllowed}
	}()
	select {
	case result := <-done:
		return result
	case <-time.After(wait):
		return folderResult{Folder: name, Status: folderNoAnswer, Detail: fmt.Sprintf("no answer in %s", wait)}
	}
}

func classifyFolderError(name string, err error) folderResult {
	status := folderDenied
	if errors.Is(err, fs.ErrNotExist) {
		status = folderMissing
	}
	return folderResult{Folder: name, Status: status, Detail: err.Error()}
}

func probeFolders(home string, wait time.Duration) []folderResult {
	results := make([]folderResult, 0, len(protectedFolders))
	for _, folder := range protectedFolders {
		results = append(results, probeFolder(folder.name, filepath.Join(home, folder.name), wait))
	}
	return results
}

// bundleOf is the .app holding an executable, resolved through the Homebrew link.
func bundleOf(executable string) (string, error) {
	resolved, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return "", err
	}
	const marker = ".app/Contents/MacOS/"
	index := strings.LastIndex(resolved, marker)
	if index < 0 {
		return "", fmt.Errorf("%s is not inside an app bundle, so macOS has no app to ask for", resolved)
	}
	return resolved[:index+len(".app")], nil
}

// foregroundArgs is the argv `open` hands the bundle. -n starts a new instance, since
// `open -a` on a bundle already running (the daemon) ignores --args.
func foregroundArgs(bundle, resultPath string) []string {
	return []string{"-n", "-W", "-a", bundle, "--args", "grant-folders", "--here", "--result", resultPath}
}

func renderFolderResults(w io.Writer, results []folderResult) bool {
	ok := true
	var resets []string
	for _, result := range results {
		line := fmt.Sprintf("%s: %s", result.Folder, result.Status)
		if result.Detail != "" {
			line += " (" + result.Detail + ")"
		}
		_, _ = fmt.Fprintln(w, line)
		if result.Status == folderAllowed {
			continue
		}
		ok = false
		for _, folder := range protectedFolders {
			if folder.name == result.Folder {
				resets = append(resets, "tccutil reset "+folder.service+" dev.coilyco.treehouse")
			}
		}
	}
	if len(resets) > 0 {
		// A denial with no alert is a stored Don't Allow, which macOS never asks again.
		_, _ = fmt.Fprintf(w, "A denial that raised no alert is an earlier Don't Allow. Reset it, then run this again:\n  %s\n",
			strings.Join(resets, "\n  "))
	}
	return ok
}

func newGrantFoldersCommand() *cli.Command {
	return &cli.Command{
		Name:  "grant-folders",
		Usage: "make macOS ask once for Desktop, Documents and Downloads, in the name of the Treehouse bundle",
		Description: "macOS asks only for a process that is not an Apple binary, so the bundle's own code does\n" +
			"the reading, from a launch macOS attributes to the bundle and not to the shell that ran this.\n" +
			"Answer Allow on each alert. A seat's ls and cat then read the folders with no prompt.\n" +
			"See docs/treehouse-desktop-grant.md.",
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "here", Hidden: true, Usage: "read the folders in this process"},
			&cli.StringFlag{Name: "result", Hidden: true, Usage: "where --here writes its answer as JSON"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if runtime.GOOS != "darwin" {
				return withExit(exitUsage, fmt.Errorf("grant-folders is for macOS, where TCC guards these folders"))
			}
			if cmd.Bool("here") {
				return runGrantFoldersHere(cmd.String("result"))
			}
			return runGrantFoldersLaunch(ctx, cmd.Root().Writer)
		},
	}
}

func runGrantFoldersHere(resultPath string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	raw, err := json.Marshal(probeFolders(home, folderAnswerWait))
	if err != nil {
		return err
	}
	if resultPath == "" {
		return withExit(exitUsage, fmt.Errorf("--here needs --result"))
	}
	return os.WriteFile(resultPath, raw, 0o600)
}

func runGrantFoldersLaunch(ctx context.Context, out io.Writer) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	bundle, err := bundleOf(executable)
	if err != nil {
		return withExit(exitMissing, err)
	}
	dir, err := os.MkdirTemp("", "treehouse-grant-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	resultPath := filepath.Join(dir, "result.json")

	_, _ = fmt.Fprintf(out, "Opening %s. Answer Allow on each macOS alert.\n", bundle)
	ctx, cancel := context.WithTimeout(ctx, time.Duration(len(protectedFolders)+1)*folderAnswerWait)
	defer cancel()
	if raw, err := exec.CommandContext(ctx, "/usr/bin/open", foregroundArgs(bundle, resultPath)...).CombinedOutput(); err != nil {
		return fmt.Errorf("open: %w: %s", err, strings.TrimSpace(string(raw)))
	}
	raw, err := os.ReadFile(resultPath)
	if err != nil {
		return fmt.Errorf("the foreground launch left no answer: %w", err)
	}
	var results []folderResult
	if err := json.Unmarshal(raw, &results); err != nil {
		return err
	}
	if !renderFolderResults(out, results) {
		return withExit(exitFailure, fmt.Errorf("not every folder is readable"))
	}
	return nil
}
