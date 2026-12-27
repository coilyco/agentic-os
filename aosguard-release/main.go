// Package main launches the generated AOSguard binary with its bundled bridge.
package main

import (
	"embed"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/coilyco/agentic-os/aosguard-release/kubectlread"
)

//go:embed payload/aosguard payload/agentic_os/*
var payload embed.FS

func writePayload(root string) error {
	return fs.WalkDir(payload, "payload", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel("payload", path)
		if err != nil || relative == "." {
			return err
		}
		destination := filepath.Join(root, relative)
		if relative == "aosguard" && runtime.GOOS == "windows" {
			destination += ".exe"
		}
		if entry.IsDir() {
			return os.MkdirAll(destination, 0o755)
		}
		contents, err := payload.ReadFile(path)
		if err != nil {
			return err
		}
		mode := fs.FileMode(0o644)
		if relative == "aosguard" {
			mode = 0o755
		}
		return os.WriteFile(destination, contents, mode)
	})
}

func main() {
	os.Exit(run(os.Args[1:]))
}

// run returns the exit code rather than exiting, because os.Exit skips the deferred
// removal and a failed command would leave its payload in temp.
func run(args []string) int {
	temporary, err := os.MkdirTemp("", "aosguard-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(temporary)

	if err := writePayload(temporary); err != nil {
		panic(err)
	}

	binary := filepath.Join(temporary, "aosguard")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	bridgeRoot := filepath.Join(temporary, "agentic_os_parent")
	if err := os.MkdirAll(bridgeRoot, 0o755); err != nil {
		panic(err)
	}
	if err := os.Rename(filepath.Join(temporary, "agentic_os"), filepath.Join(bridgeRoot, "agentic_os")); err != nil {
		panic(err)
	}
	command := exec.Command(binary, args...)
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	command.Env = append(os.Environ(), "PYTHONPATH="+bridgeRoot)
	// The last value of a repeated name wins, so an empty KUBECONFIG is replaced.
	if config := kubectlread.Kubeconfig(args, os.Getenv); config != "" {
		command.Env = append(command.Env, "KUBECONFIG="+config)
	}
	if err := command.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return exit.ExitCode()
		}
		panic(err)
	}
	return 0
}
