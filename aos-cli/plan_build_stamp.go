package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// agent-compose writes build.json last in each converge, naming the sha256 of
// every output of that run. A plan it no longer matches came from another run.
const buildStampName = "build.json"

// warnPlanBuildDrift says so when the plan on disk is not the one the build
// stamp beside it names. It never stops a launch, and a host with no stamp stays silent.
func warnPlanBuildDrift(stderr io.Writer, planFile string) {
	if filepath.Base(planFile) != "repository-plan.yaml" {
		return
	}
	stamp, err := os.ReadFile(filepath.Join(filepath.Dir(planFile), buildStampName))
	if err != nil {
		return
	}
	var parsed struct {
		BuildID string            `json:"build_id"`
		Files   map[string]string `json:"files"`
	}
	if json.Unmarshal(stamp, &parsed) != nil {
		return
	}
	want, stamped := parsed.Files["repository-plan.yaml"]
	if !stamped {
		return
	}
	plan, err := os.ReadFile(planFile)
	if err != nil {
		return
	}
	sum := sha256.Sum256(plan)
	if hex.EncodeToString(sum[:]) == want {
		return
	}
	fmt.Fprintf(stderr,
		"aos: %s differs from agent-compose build %s, so it came from another run. Run agent-compose compose.\n",
		planFile, parsed.BuildID)
}
