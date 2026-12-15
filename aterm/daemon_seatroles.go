package main

import (
	"fmt"
	"slices"
	"strings"
)

// seatRolesEnv names the only roles a host runs seats of, comma-separated. It is
// operator-local like the seat limit, and unset means any role (COI-4764).
const seatRolesEnv = "ATERM_SEAT_ROLES"

// parseSeatRoles refuses a misspelled entry at startup, where it would otherwise block a
// role without saying why.
func parseSeatRoles(entries []string) ([]string, error) {
	return parseRoleList(seatRolesEnv, entries)
}

// parseRoleList reads a setting that lists roles, named for its error.
func parseRoleList(setting string, entries []string) ([]string, error) {
	roles := []string{}
	for _, entry := range entries {
		role := strings.TrimSpace(entry)
		if role == "" {
			continue
		}
		if !safeRoleSlug(role) {
			return nil, fmt.Errorf("%s: %q is not a role slug", setting, role)
		}
		if !slices.Contains(roles, role) {
			roles = append(roles, role)
		}
	}
	return roles, nil
}

// seatRoleError is why a seat of this role does not start on a host with a role list.
func seatRoleError(role string, roles []string) error {
	if len(roles) == 0 || slices.Contains(roles, role) {
		return nil
	}
	return withExit(exitOffRoster, fmt.Errorf(
		"this host runs seats of %s only, so no %s seat starts here", strings.Join(roles, ", "), role))
}
