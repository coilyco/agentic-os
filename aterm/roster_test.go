package main

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func loadRosterFixture(t *testing.T) rosterDocument {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "roster.json"))
	if err != nil {
		t.Fatalf("read roster fixture: %v", err)
	}
	document, err := parseCatalogueRoster(t, raw)
	if err != nil {
		t.Fatalf("parse roster fixture: %v", err)
	}
	return document
}

// parseCatalogueRoster parses a fixture with its own live roles as the role list.
func parseCatalogueRoster(t *testing.T, raw []byte) (rosterDocument, error) {
	t.Helper()
	return parseRoster(raw, registryFromCatalogue(t, raw))
}

// registryFromCatalogue stands in for roles.json: a fixture's live roles, so no
// test keeps a role list of its own.
func registryFromCatalogue(t *testing.T, raw []byte) []registryRole {
	t.Helper()
	var document rosterDocument
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatalf("decode the catalogue: %v", err)
	}
	registry := []registryRole{}
	for _, item := range document.Items {
		if !item.Archived {
			registry = append(registry, registryRole{Slug: item.Slug, DisplayName: item.DisplayName, Color: "#102030"})
		}
	}
	return registry
}

func TestParseRosterRejectsDriftedContracts(t *testing.T) {
	cases := map[string]string{
		"wrong format": `{"format":"agent-compose.catalog.v2","items":[{"slug":"eng-platform"}]}`,
		"no items":     `{"format":"agent-compose.catalog.v1","items":[]}`,
		"unsafe slug":  `{"format":"agent-compose.catalog.v1","items":[{"slug":"../etc"}]}`,
		"not json":     `{`,
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := parseRoster([]byte(raw), []registryRole{{Slug: "eng-platform", DisplayName: "Platform Engineer", Color: "#709b62"}}); err == nil {
				t.Fatal("expected the roster to be rejected")
			}
		})
	}
}

// The registry decides which roles are live. A catalogue role it does not name stays
// out, archived or not, so nothing downstream reaches a retired role.
func TestParseRosterKeepsOnlyRegistryRolesInRegistryOrder(t *testing.T) {
	raw := `{"format":"agent-compose.catalog.v1","items":[
		{"slug":"eng-platform","seats":[{"harness":"claude"}]},
		{"slug":"analyst","archived":true,"seats":[{"harness":"claude"},{"harness":"codex"}]},
		{"slug":"scientist","seats":[{"harness":"claude"}]}
	]}`
	registry := []registryRole{
		{Slug: "scientist", DisplayName: "Scientist", Color: "#111111"},
		{Slug: "eng-platform", DisplayName: "Engineer", Color: "#222222"},
	}
	document, err := parseRoster([]byte(raw), registry)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := document.slugs(); len(got) != 2 || got[0] != "scientist" || got[1] != "eng-platform" {
		t.Fatalf("slugs = %v, want the registry's roles in its order", got)
	}
	if _, ok := document.role("analyst"); ok {
		t.Fatal("a role outside the registry must not resolve, or a named launch still reaches it")
	}
	for _, role := range listRoster(document).Roles {
		if role.Slug == "analyst" {
			t.Fatal("a role outside the registry must not be listed or completed")
		}
	}
}

// Name and color are the registry's even where the catalogue says otherwise.
func TestParseRosterTakesNameAndColorFromTheRegistry(t *testing.T) {
	raw := `{"format":"agent-compose.catalog.v1","items":[
		{"slug":"eng-platform","display_name":"Old Name","favorite_color":"#000000","purpose":"Build.","seats":[{"harness":"claude"}]}
	]}`
	registry := []registryRole{{Slug: "eng-platform", DisplayName: "Platform Engineer", Color: "#709b62"}}
	document, err := parseRoster([]byte(raw), registry)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	role, _ := document.role("eng-platform")
	if role.DisplayName != "Platform Engineer" || role.FavoriteColor != "#709b62" {
		t.Fatalf("name %q color %q, want the registry's", role.DisplayName, role.FavoriteColor)
	}
	if role.Purpose != "Build." || len(role.nativeSeats()) != 1 {
		t.Fatalf("purpose %q and %d seats should still come from the catalogue", role.Purpose, len(role.nativeSeats()))
	}
}

// A registry role the catalogue lacks, or has archived, has nothing to start. It stays
// listed as not launchable so the gap is visible rather than a silent disappearance.
func TestParseRosterListsAnUncatalogedRegistryRoleWithNoSeats(t *testing.T) {
	raw := `{"format":"agent-compose.catalog.v1","items":[
		{"slug":"analyst","archived":true,"seats":[{"harness":"claude"}]}
	]}`
	registry := []registryRole{
		{Slug: "analyst", DisplayName: "Analyst", Color: "#111111"},
		{Slug: "newcomer", DisplayName: "Newcomer", Color: "#222222"},
	}
	document, err := parseRoster([]byte(raw), registry)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	for _, slug := range []string{"analyst", "newcomer"} {
		role, ok := document.role(slug)
		if !ok {
			t.Fatalf("%s should be listed", slug)
		}
		if len(role.nativeSeats()) != 0 {
			t.Fatalf("%s has no live catalogue entry, so no launchable seat", slug)
		}
	}
}

func TestParseRosterRefusesAnEmptyRegistry(t *testing.T) {
	raw := `{"format":"agent-compose.catalog.v1","items":[{"slug":"eng-platform"}]}`
	if _, err := parseRoster([]byte(raw), nil); err == nil {
		t.Fatal("expected an empty role list to be rejected")
	}
}

func TestNativeSeatsDropsSeatsWithNoNativeHarness(t *testing.T) {
	document := loadRosterFixture(t)
	frontend, ok := document.role("frontend-eng")
	if !ok {
		t.Fatal("fixture is missing the frontend role")
	}
	if !seatInRole("penpot", frontend) {
		t.Fatal("fixture should carry the penpot catalogue seat")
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
	roles := []string{"eng-platform", "sysadmin", "scientist", "frontend-eng", "game-dev", "prod-director", "dev-advocate", "analyst"}
	// The near misses are built rather than spelled, so the repo's spell-check
	// does not read a deliberate typo fixture as a real one.
	cases := []struct {
		value string
		want  string
	}{
		{value: transpose("eng-platform", 5), want: "eng-platform"},
		{value: drop("sysadmin", 6), want: "sysadmin"},
		{value: drop("dev-advocate", 3), want: "dev-advocate"},
		{value: drop("game-dev", 4), want: "game-dev"},
		{value: transpose("frontend-eng", 4), want: "frontend-eng"},
	}
	for _, testCase := range cases {
		t.Run(testCase.value, func(t *testing.T) {
			suggestions := suggest(testCase.value, roles)
			if len(suggestions) == 0 || suggestions[0] != testCase.want {
				t.Fatalf("suggest(%q) = %v, want %q first", testCase.value, suggestions, testCase.want)
			}
		})
	}
	// "ops" and "prod-director" are two edits apart, which is most of a three-letter word.
	if suggestions := suggest("ops", roles); len(suggestions) != 0 {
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

// Catalogue fields aterm reads nowhere, each with why. A new field fails the round trip
// until rosterRole declares it or it earns a line here.
var rosterWaived = map[string]string{
	"items[].background":         "the window paints from the overlay's background",
	"items[].derives":            "each catalogue role already arrives complete",
	"items[].model_tiers[]":      "a launch reads the tier on each seat",
	"items[].personalities[]":    "the overlay carries the personalities a card and a brand draw",
	"items[].seats[].legal_name": "no aterm surface shows a seat's legal name",
	"items[].skill":              "agent-compose installs the role skill at launch",
	"items[].skill_digest":       "agent-compose installs the role skill at launch",
	"items[].skill_source":       "agent-compose installs the role skill at launch",
}

var listIndex = regexp.MustCompile(`\[\d+\]`)

// droppedRosterFields decodes past parseRoster, which would hide the archived roles.
func droppedRosterFields(t *testing.T, raw []byte) []string {
	t.Helper()
	var document rosterDocument
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatalf("decode the catalogue: %v", err)
	}
	encoded, err := json.Marshal(document)
	if err != nil {
		t.Fatalf("re-encode the catalogue: %v", err)
	}
	decoded := leaves(t, encoded)
	dropped := map[string]bool{}
	for path, want := range leaves(t, raw) {
		field := listIndex.ReplaceAllString(path, "[]")
		if _, excused := rosterWaived[field]; excused {
			continue
		}
		if got, present := decoded[path]; !present || got != want {
			dropped[field] = true
		}
	}
	return slices.Sorted(maps.Keys(dropped))
}

// Runs without agent-compose. contract_test.go walks the live catalogue for new fields.
func TestRosterFixtureDiscardsNoField(t *testing.T) {
	for _, field := range droppedRosterFields(t, fixture(t, "roster.json")) {
		t.Errorf("the catalogue fixture ships %s and aterm does not keep it", field)
	}
}
