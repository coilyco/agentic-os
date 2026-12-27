package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"
)

var updateCredentialGolden = flag.Bool(
	"update-credential-golden", false, "rewrite testdata/harness-credentials/environment.golden",
)

// The golden was recorded from the environment code before it moved behind the
// registry, so it holds behavior, and a key added to an entry shows as one diff.
func TestHarnessCredentialEnvironmentHoldsItsGolden(t *testing.T) {
	var universe []string
	for _, entry := range harnessCredentials {
		universe = append(universe, entry.plain...)
	}
	for _, entry := range harnessCredentials {
		universe = append(universe, entry.auth...)
	}
	universe = append(universe, withheldAnthropicKeys...)

	for _, key := range universe {
		t.Setenv(key, "x")
	}
	var out strings.Builder
	fmt.Fprintf(&out, "forwarded auth=true: %s\n", strings.Join(forwardedEnvironment(true), " "))
	fmt.Fprintf(&out, "forwarded auth=false: %s\n", strings.Join(forwardedEnvironment(false), " "))
	for _, key := range universe {
		t.Setenv(key, "")
	}
	for _, key := range universe {
		t.Setenv(key, "x")
		fmt.Fprintf(&out, "only %s: claude=%v codex=%v\n",
			key, claudeEnvironmentAuthPresent(), codexEnvironmentAuthPresent())
		t.Setenv(key, "")
	}
	kept := harnessEnvironment([]string{
		"ANTHROPIC_API_KEY=a", "ANTHROPIC_MODELS_API_KEY=b", "ANTHROPIC_API_KEY_FILE=c", "PATH=/bin",
	})
	fmt.Fprintf(&out, "harness environment: %s\n", strings.Join(kept, " "))

	const path = "testdata/harness-credentials/environment.golden"
	if *updateCredentialGolden {
		if err := os.WriteFile(path, []byte(out.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != string(want) {
		t.Errorf("credential environment drifted from its golden.\ngot:\n%swant:\n%s", got, want)
	}
}
