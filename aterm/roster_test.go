package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/coilyco/agentic-os/aos-cli/roles"
)

func loadRosterFixture(t *testing.T) rosterDocument {
	t.Helper()
	return rosterFrom(t, fixture(t, "roster.json"))
}

// fixtureRoles parses a roles.json shaped fixture through the one loader.
func fixtureRoles(t *testing.T, raw []byte) roles.Document {
	t.Helper()
	document, err := roles.Parse(raw)
	if err != nil {
		t.Fatalf("parse the role fixture: %v", err)
	}
	return document
}

func rosterFrom(t *testing.T, raw []byte) rosterDocument {
	t.Helper()
	return rosterFromRoles(fixtureRoles(t, raw))
}

// rolesDeps makes a test's deps read this role list instead of the embedded one.
func rolesDeps(deps commandDeps, document roles.Document) commandDeps {
	deps.roles = func() (roles.Document, error) { return document, nil }
	return deps
}

func TestRosterFromRolesCarriesEveryFieldTheReadersUse(t *testing.T) {
	document := rosterFromRoles(fixtureRoles(t, []byte(`{"format":"aos.roles.v2","identity_adjectives":["Calm"],"roles":[
		{"slug":"b-role","display_name":"B Role","color":"#0a0b0c","purpose":"Does b.",
		 "identity":{"name":"Otter","pronouns":"they"},"pinned_by_default":true,
		 "seats":[{"key":"claude","harness":"claude","name":"Otter","pronouns":"they","tier":"frontier"},
		          {"key":"holmesgpt","harness":"holmesgpt","name":"Otter"}]}]}`)))
	role, ok := document.role("b-role")
	if !ok {
		t.Fatal("the role should resolve")
	}
	if role.DisplayName != "B Role" || role.FavoriteColor != "#0a0b0c" || role.Purpose != "Does b." ||
		role.Identity != (rosterIdentity{Name: "Otter", Pronouns: "they"}) || !role.PinnedByDefault {
		t.Fatalf("role = %+v", role)
	}
	if len(role.Seats) != 2 || role.Seats[0].Tier != "frontier" || role.Seats[0].Pronouns != "they" || role.Seats[0].Name != "Otter" {
		t.Fatalf("seats = %+v, want both kept in order with their fields", role.Seats)
	}
	if got := role.nativeSeats(); len(got) != 1 || got[0].Harness != "claude" {
		t.Fatalf("native seats = %+v, want the claude seat only", got)
	}
	if len(document.IdentityAdjectives) != 1 || document.IdentityAdjectives[0] != "Calm" {
		t.Fatalf("adjectives = %v", document.IdentityAdjectives)
	}
}

// A role file the loader refuses stops every reader, so no surface runs on half a list.
func TestLoadRosterRefusesARoleListTheLoaderRejects(t *testing.T) {
	deps := commandDeps{roles: func() (roles.Document, error) { return roles.Document{}, fmt.Errorf("empty") }}
	if _, err := loadRoster(deps); err == nil || !strings.Contains(err.Error(), "load the role list") {
		t.Fatalf("err = %v, want the load failure named", err)
	}
}

// A role the list does not name is in no surface, so a named launch cannot reach it.
func TestLoadRosterListsOnlyTheRolesTheListNames(t *testing.T) {
	deps := rolesDeps(commandDeps{}, fixtureRoles(t, fixture(t, "roster.json")))
	document, err := loadRoster(deps)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := document.role("analyst"); ok {
		t.Fatal("a role outside the list must not resolve")
	}
	if got := document.slugs(); len(got) == 0 || got[0] != "eng-platform" {
		t.Fatalf("slugs = %v, want the list's roles in its order", got)
	}
}

func TestNativeSeatsDropsSeatsWithNoNativeHarness(t *testing.T) {
	document := loadRosterFixture(t)
	frontend, ok := document.role("frontend-eng")
	if !ok {
		t.Fatal("fixture is missing the frontend role")
	}
	if !seatInRole("penpot", frontend) {
		t.Fatal("fixture should carry the penpot seat")
	}
	for _, seat := range frontend.nativeSeats() {
		if seat.Harness == "penpot" {
			t.Fatal("penpot has no native harness and must not be launchable")
		}
	}
	if len(frontend.nativeSeats()) == 0 {
		t.Fatal("frontend should keep at least one native seat")
	}
}

// A slug that turned over is the common way to reach the error path, so the
// message has to carry the live roster rather than only refusing.
func TestUnknownRoleErrorNamesEveryLiveRole(t *testing.T) {
	document := loadRosterFixture(t)
	message := unknownRoleError("engineer", document).Error()
	for _, slug := range document.slugs() {
		if !strings.Contains(message, slug) {
			t.Fatalf("error should name live role %q: %s", slug, message)
		}
	}
}

func TestSuggestKeepsNearMissesAndDropsShortCollisions(t *testing.T) {
	candidates := []string{"eng-platform", "sysadmin", "scientist", "frontend-eng", "game-dev", "prod-director", "prod-manager", "analyst"}
	// The near misses are built rather than spelled, so the repo's spell-check
	// does not read a deliberate typo fixture as a real one.
	cases := []struct {
		value string
		want  string
	}{
		{value: transpose("eng-platform", 5), want: "eng-platform"},
		{value: drop("sysadmin", 6), want: "sysadmin"},
		{value: drop("prod-manager", 3), want: "prod-manager"},
		{value: drop("game-dev", 4), want: "game-dev"},
		{value: transpose("frontend-eng", 4), want: "frontend-eng"},
	}
	for _, testCase := range cases {
		t.Run(testCase.value, func(t *testing.T) {
			suggestions := suggest(testCase.value, candidates)
			if len(suggestions) == 0 || suggestions[0] != testCase.want {
				t.Fatalf("suggest(%q) = %v, want %q first", testCase.value, suggestions, testCase.want)
			}
		})
	}
	// "ops" and "prod-director" are two edits apart, which is most of a three-letter word.
	if suggestions := suggest("ops", candidates); len(suggestions) != 0 {
		t.Fatalf("suggest(\"ops\") = %v, want no suggestion", suggestions)
	}
}

func TestSuggestionLimitScalesWithLength(t *testing.T) {
	if suggestionLimit(3) != 1 || suggestionLimit(8) != 2 || suggestionLimit(20) != 3 {
		t.Fatal("suggestion limit should widen as the slug gets longer")
	}
}

func TestUnknownSeatErrorSeparatesUnknownFromUnlaunchable(t *testing.T) {
	document := loadRosterFixture(t)
	frontend, _ := document.role("frontend-eng")
	unlaunchable := unknownSeatError("penpot", frontend).Error()
	if !strings.Contains(unlaunchable, "no native harness") {
		t.Fatalf("a real seat with no harness should say so: %s", unlaunchable)
	}
	unknown := unknownSeatError("nonsense", frontend).Error()
	if !strings.Contains(unknown, "is not a frontend-eng seat") {
		t.Fatalf("an unknown seat should say so: %s", unknown)
	}
	for _, message := range []string{unlaunchable, unknown} {
		if !strings.Contains(message, "claude") {
			t.Fatalf("seat errors should list the launchable seats: %s", message)
		}
	}
}

func TestHumanList(t *testing.T) {
	cases := map[string][]string{
		"":                   {},
		"one":                {"one"},
		"one or two":         {"one", "two"},
		"one, two, or three": {"one", "two", "three"},
	}
	for want, values := range cases {
		if got := humanList(values); got != want {
			t.Fatalf("humanList(%v) = %q, want %q", values, got, want)
		}
	}
}

func TestSafeRoleSlug(t *testing.T) {
	for _, value := range []string{"eng-platform", "game-dev", "a", "role-2"} {
		if !safeRoleSlug(value) {
			t.Fatalf("%q should be a safe slug", value)
		}
	}
	for _, value := range []string{"", "Platform", "-role", "9role", "role/../etc", "role name"} {
		if safeRoleSlug(value) {
			t.Fatalf("%q should not be a safe slug", value)
		}
	}
}

// transpose swaps the runes at index and index+1, the shape of a fast-typing slip.
func transpose(value string, index int) string {
	runes := []rune(value)
	runes[index], runes[index+1] = runes[index+1], runes[index]
	return string(runes)
}

// drop removes the rune at index, the shape of a missed key.
func drop(value string, index int) string {
	runes := []rune(value)
	return string(append(runes[:index:index], runes[index+1:]...))
}
