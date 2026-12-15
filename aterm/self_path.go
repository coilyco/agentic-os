package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// runnableSelf is the path that runs treehouse again. An upgrade removes the versioned
// file a long-lived process started from, as brew does on Linux (COI-5056).
func runnableSelf() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	return runnableAt(self, exec.LookPath)
}

func runnableAt(self string, lookPath func(string) (string, error)) (string, error) {
	if !fileGone(self) {
		return self, nil
	}
	if stable := stableBrewFile(self); !fileGone(stable) {
		return stable, nil
	}
	name := filepath.Base(self)
	if onPath, err := lookPath(name); err == nil {
		return onPath, nil
	}
	return "", fmt.Errorf("%s, which this process started from, was removed by an upgrade and no installed "+
		"%s was found, so relaunch this seat", self, name)
}

// stableBrewFile is stableBrewEntry for a file, resolved through its directory so it
// still answers once the versioned file is gone.
func stableBrewFile(path string) string {
	return filepath.Join(stableBrewEntry(filepath.Dir(path)), filepath.Base(path))
}
