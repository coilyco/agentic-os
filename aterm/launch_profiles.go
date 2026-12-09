package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
)

const launchProfilesFormat = "aos.launch-profiles.v1"

type launchSetting struct {
	Model  string `json:"model"`
	Effort string `json:"effort"`
}

// launchProfiles is what aos pins, by role and then harness.
type launchProfiles map[string]map[string]launchSetting

// loadLaunchProfiles asks aos, which owns the profiles, so this binary carries
// no second parser of them. See docs/aterm.md.
func loadLaunchProfiles(ctx context.Context, deps commandDeps, aosBin string) (launchProfiles, error) {
	aos, err := requireBinary(deps.lookPath, aosBin)
	if err != nil {
		return nil, err
	}
	command := []string{aos, "_launch-profiles"}
	raw, err := whileWaiting2(deps.notice, command, func() ([]byte, error) {
		return deps.output(ctx, command[0], command[1:]...)
	})
	if err != nil {
		return nil, err
	}
	var document struct {
		Format string         `json:"format"`
		Roles  launchProfiles `json:"roles"`
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil, fmt.Errorf("decode the launch profiles: %w", err)
	}
	if document.Format != launchProfilesFormat {
		return nil, fmt.Errorf("the launch profiles have unsupported contract %q", document.Format)
	}
	return document.Roles, nil
}

// listRosterWithProfiles is the roster both `--list --json` and the daemon send.
// An aos that cannot answer still lists, with both keys empty and a warning.
func listRosterWithProfiles(
	ctx context.Context,
	deps commandDeps,
	aosBin string,
	document rosterDocument,
	warnings io.Writer,
) listedRoster {
	profiles, err := loadLaunchProfiles(ctx, deps, aosBin)
	if err != nil {
		fmt.Fprintf(warnings, "aterm: the roster lists no model or effort: %v\n", err)
	}
	listed := listRoster(document)
	for _, role := range listed.Roles {
		for index := range role.Seats {
			seat := &role.Seats[index]
			setting := profiles[role.Slug][seat.Harness]
			seat.Model, seat.Effort = setting.Model, setting.Effort
		}
	}
	return listed
}
