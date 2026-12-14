package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/coilyco/agentic-os/aos/mcpscope"
)

// knownHarnesses are the names x-aos.harnesses may carry, as agent-compose has them.
var knownHarnesses = []string{"claude", "codex", "goose", "opencode"}

// mcpOfferedTo is false for a server limited to other harnesses (COI-4918).
func mcpOfferedTo(harnesses []string, harness string) bool {
	return mcpscope.ForHarness(harnesses, harness)
}

func validateMCPHarnesses(server string, harnesses []string) error {
	for _, harness := range harnesses {
		if !slices.Contains(knownHarnesses, harness) {
			return fmt.Errorf("MCP server %q is limited to harness %q, which is not one of %s", server, harness, strings.Join(knownHarnesses, ", "))
		}
	}
	return nil
}
