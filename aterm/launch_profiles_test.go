package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

const profiledRoster = `{"format":"aos.roles.v2","roles":[
	{"slug":"eng-platform","display_name":"P","color":"#000001","identity":{"name":"Pe"},"seats":[{"key":"claude","harness":"claude","name":"Pe"},{"key":"codex","harness":"codex","name":"Pe"}]},
	{"slug":"unprofiled","display_name":"U","color":"#000002","identity":{"name":"Un"},"seats":[{"key":"claude","harness":"claude","name":"Un"}]}]}`

// seatsOf decodes into maps, because a struct cannot tell "" from a missing key.
func seatsOf(t *testing.T, listed listedRoster) []map[string]any {
	t.Helper()
	encoded, err := json.Marshal(listed)
	if err != nil {
		t.Fatal(err)
	}
	var back struct {
		Roles []struct {
			Seats []map[string]any `json:"seats"`
		} `json:"roles"`
	}
	if err := json.Unmarshal(encoded, &back); err != nil {
		t.Fatal(err)
	}
	var seats []map[string]any
	for _, role := range back.Roles {
		seats = append(seats, role.Seats...)
	}
	return seats
}

func profiledListing(t *testing.T, reply string, refusal error) ([]map[string]any, string) {
	t.Helper()
	document := rosterFrom(t, []byte(profiledRoster))
	var spawns []recordedSpawn
	deps := stubDeps(t, &spawns, true)
	deps.output = func(_ context.Context, _ string, args ...string) ([]byte, error) {
		if len(args) != 1 || args[0] != "_launch-profiles" {
			return nil, fmt.Errorf("unexpected read: %v", args)
		}
		return []byte(reply), refusal
	}
	warnings := &bytes.Buffer{}
	listed := listRosterWithProfiles(context.Background(), deps, "aos", document, warnings)
	return seatsOf(t, listed), warnings.String()
}

func wantSettings(t *testing.T, seats []map[string]any, want [][2]string) {
	t.Helper()
	if len(seats) != len(want) {
		t.Fatalf("seats = %d, want %d", len(seats), len(want))
	}
	for index, seat := range seats {
		model, hasModel := seat["model"]
		effort, hasEffort := seat["effort"]
		if !hasModel || !hasEffort || model != want[index][0] || effort != want[index][1] {
			t.Errorf("seat %d = %v, want both keys as %q", index, seat, want[index])
		}
	}
}

func TestRosterSeatsCarryTheLaunchProfile(t *testing.T) {
	seats, warnings := profiledListing(t, `{"format":"aos.launch-profiles.v1","roles":{
		"eng-platform":{"claude":{"model":"claude-opus-5-5","effort":"high"}}}}`, nil)
	wantSettings(t, seats, [][2]string{{"claude-opus-5-5", "high"}, {"", ""}, {"", ""}})
	if warnings != "" {
		t.Errorf("warnings = %q, want none", warnings)
	}
}

func TestRosterLeavesBothKeysOutWhenAOSCannotAnswer(t *testing.T) {
	cases := map[string]struct {
		reply   string
		refusal error
	}{
		"older aos":      {refusal: fmt.Errorf("no such verb")},
		"other contract": {reply: `{"format":"aos.launch-profiles.v2","roles":{}}`},
		"not json":       {reply: "claude\n"},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			seats, warnings := profiledListing(t, testCase.reply, testCase.refusal)
			if len(seats) != 3 {
				t.Fatalf("seats = %d, want the roster still listed", len(seats))
			}
			for _, seat := range seats {
				_, hasModel := seat["model"]
				_, hasEffort := seat["effort"]
				if hasModel || hasEffort {
					t.Errorf("seat = %v, want neither key, since \"\" would claim the default", seat)
				}
			}
			if !strings.Contains(warnings, "no model or effort") {
				t.Errorf("warnings = %q, want the failure named", warnings)
			}
		})
	}
}
