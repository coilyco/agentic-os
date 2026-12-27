package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func rosterFixture(t *testing.T) rosterDocument {
	t.Helper()
	document, err := parseCatalogueRoster(t, fixture(t, "roster.json"))
	if err != nil {
		t.Fatalf("parse the roster fixture: %v", err)
	}
	return document
}

// The machine form carries the launchable view, so a caller does not have to
// re-derive which catalogue seats `agent-compose launch` can actually start.
func TestListRosterProjectsOnlyLaunchableSeats(t *testing.T) {
	document := rosterFixture(t)
	listed := listRoster(document)
	if listed.Format != rosterFormat {
		t.Fatalf("format = %q, want %q", listed.Format, rosterFormat)
	}
	if len(listed.Roles) != len(document.Items) {
		t.Fatalf("roles = %d, want every live role %d", len(listed.Roles), len(document.Items))
	}
	for index, role := range listed.Roles {
		source := document.Items[index]
		if role.Slug != source.Slug || role.DisplayName != source.DisplayName {
			t.Fatalf("role %d = %q, want %q", index, role.Slug, source.Slug)
		}
		if role.Launchable != (len(role.Seats) > 0) {
			t.Fatalf("%s launchable = %v with %d seats", role.Slug, role.Launchable, len(role.Seats))
		}
		for _, seat := range role.Seats {
			if !isNativeHarness(seat.Harness) {
				t.Fatalf("%s lists non-native seat %q", role.Slug, seat.Harness)
			}
		}
		if len(role.Seats) == len(source.Seats) && len(source.Seats) > len(source.nativeSeats()) {
			t.Fatalf("%s kept a catalogue seat that cannot launch", role.Slug)
		}
	}
}

// Two writers over one roster, and the human one is the default.
func TestWriteRosterJSONParsesAndStaysBesideTheHumanForm(t *testing.T) {
	document := rosterFixture(t)
	machine := &bytes.Buffer{}
	if err := writeRosterJSON(machine, listRoster(document)); err != nil {
		t.Fatalf("write JSON roster: %v", err)
	}
	var decoded listedRoster
	if err := json.Unmarshal(machine.Bytes(), &decoded); err != nil {
		t.Fatalf("the JSON roster does not parse: %v", err)
	}
	if len(decoded.Roles) == 0 || decoded.Roles[0].Purpose == "" {
		t.Fatalf("decoded roster = %+v", decoded)
	}
	human := &bytes.Buffer{}
	if err := writeRoster(human, document); err != nil {
		t.Fatalf("write human roster: %v", err)
	}
	if strings.HasPrefix(strings.TrimSpace(human.String()), "{") {
		t.Fatal("the default --list should stay the human form")
	}
}

func TestListJSONThroughTheCommandAndTheFlagGuard(t *testing.T) {
	var spawns []recordedSpawn
	out, err := runAterm(t, stubDeps(t, &spawns, true), "--list", "--json")
	if err != nil {
		t.Fatalf("list --json: %v", err)
	}
	var decoded listedRoster
	if err := json.Unmarshal([]byte(out), &decoded); err != nil {
		t.Fatalf("--list --json did not emit JSON: %v\n%s", err, out)
	}
	if len(decoded.Roles) == 0 {
		t.Fatal("--list --json emitted no roles")
	}
	// A flag that silently does nothing is worse than one that says so.
	_, err = runAterm(t, stubDeps(t, &spawns, true), "--json", "eng-platform", "claude")
	if err == nil || !strings.Contains(err.Error(), "--json applies to") {
		t.Fatalf("--json on a launch should refuse: %v", err)
	}
	if len(spawns) != 0 {
		t.Fatalf("nothing should have been spawned: %v", spawns)
	}
}

// COI-3631: the registry names the tab a role opens on, and the roster frame carries it
// beside the role, left out for a role that names none.
func TestListRosterCarriesOpensOnFromTheRegistryAndLeavesItOutWhenAbsent(t *testing.T) {
	raw := `{"format":"` + catalogFormat + `","items":[
		{"slug":"ops","display_name":"O","seats":[{"key":"k","harness":"claude"}]},
		{"slug":"other","display_name":"X","seats":[{"key":"k","harness":"claude"}]}]}`
	registry := registryFromCatalogue(t, []byte(raw))
	registry[0].OpensOn = "terminal"
	document, err := parseRoster([]byte(raw), registry)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	encoded, err := json.Marshal(listRoster(document))
	if err != nil {
		t.Fatal(err)
	}
	var back struct {
		Roles []map[string]any `json:"roles"`
	}
	if err := json.Unmarshal(encoded, &back); err != nil {
		t.Fatal(err)
	}
	if got := back.Roles[0]["opens_on"]; got != "terminal" {
		t.Errorf("the named role carries opens_on = %v, want terminal", got)
	}
	if _, present := back.Roles[1]["opens_on"]; present {
		t.Errorf("a role naming no tab must leave opens_on out: %v", back.Roles[1])
	}
}

// agent-compose owns the attribute, and the relay carries it as it is. A role without
// it reads false, which the machine form leaves out.
func TestListRosterRelaysPinnedByDefaultAndLeavesItOutWhenAbsent(t *testing.T) {
	raw := `{"format":"` + catalogFormat + `","items":[
		{"slug":"coordinator","display_name":"C","pinned_by_default":true,"seats":[{"key":"k","harness":"claude"}]},
		{"slug":"other","display_name":"O","seats":[{"key":"k","harness":"claude"}]}]}`
	document, err := parseCatalogueRoster(t, []byte(raw))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	encoded, err := json.Marshal(listRoster(document))
	if err != nil {
		t.Fatal(err)
	}
	var back struct {
		Roles []map[string]any `json:"roles"`
	}
	if err := json.Unmarshal(encoded, &back); err != nil {
		t.Fatal(err)
	}
	if got := back.Roles[0]["pinned_by_default"]; got != true {
		t.Errorf("the flagged role carries pinned_by_default = %v, want true", got)
	}
	if _, present := back.Roles[1]["pinned_by_default"]; present {
		t.Errorf("a role without the attribute must leave it out: %v", back.Roles[1])
	}
}
