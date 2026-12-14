// Package mcpscope is the one rule for which seats an mcporter.json server's x-aos
// offers it to. aos and the treehouse daemon both import it.
package mcpscope

import "slices"

// ForSeatProfile is false only for another role's browser profile. That is isolation,
// and role access scoping was removed (COI-5016).
func ForSeatProfile(profile, role string) bool {
	return profile == "" || profile == role
}

// ForHarness is false for a server limited to other harnesses (COI-4918).
func ForHarness(harnesses []string, harness string) bool {
	return len(harnesses) == 0 || slices.Contains(harnesses, harness)
}
