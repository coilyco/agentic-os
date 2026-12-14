// Package mcpscope is the one rule for which roles and harnesses an mcporter.json
// server's x-aos lists offer it to. aos and the treehouse daemon both import it.
package mcpscope

import "slices"

// ForRole is true for an untagged server, or one tagged for role.
func ForRole(roles []string, role string) bool {
	return len(roles) == 0 || slices.Contains(roles, role)
}

// ForHarness is false for a server limited to other harnesses (COI-4918).
func ForHarness(harnesses []string, harness string) bool {
	return len(harnesses) == 0 || slices.Contains(harnesses, harness)
}
