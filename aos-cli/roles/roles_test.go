package roles

import (
	"slices"
	"strings"
	"testing"
)

const fixture = `{"format":"aos.roles.v2","identity_adjectives":["Calm","Keen"],"roles":[
	{"slug":"b-role","display_name":"B Role","color":"#0a0b0c","purpose":"Does b.",
	 "identity":{"name":"Otter","pronouns":"they"},"pinned_by_default":true,"opens_on":"terminal",
	 "seats":[{"key":"claude","harness":"claude","name":"Otter","pronouns":"they","tier":"frontier"},
	          {"key":"holmesgpt","harness":"holmesgpt","name":"Otter"}]},
	{"slug":"a-role","display_name":"A Role","color":"#FFEEDD","purpose":"Does a.",
	 "identity":{"name":"Lynx"},"seats":[]}]}`

func TestParseKeepsFileOrderAndEveryField(t *testing.T) {
	document, err := Parse([]byte(fixture))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := document.Slugs(); !slices.Equal(got, []string{"b-role", "a-role"}) {
		t.Fatalf("slugs = %v, want file order", got)
	}
	role := document.Roles[0]
	if !role.PinnedByDefault || role.Identity.Pronouns != "they" || role.Purpose != "Does b." || role.OpensOn != "terminal" || document.Roles[1].OpensOn != "" {
		t.Fatalf("role = %+v, lost a role field", role)
	}
	want := []Seat{
		{Key: "claude", Harness: "claude", Name: "Otter", Pronouns: "they", Tier: "frontier"},
		{Key: "holmesgpt", Harness: "holmesgpt", Name: "Otter"},
	}
	if !slices.Equal(role.Seats, want) {
		t.Fatalf("seats = %+v, want %+v, a non-native harness stays", role.Seats, want)
	}
	if !slices.Equal(document.IdentityAdjectives, []string{"Calm", "Keen"}) {
		t.Fatalf("adjectives = %v", document.IdentityAdjectives)
	}
}

func TestParseRejectsWhatItCannotUse(t *testing.T) {
	role := func(fields string) string {
		return `{"format":"aos.roles.v2","roles":[{"slug":"a","display_name":"A","color":"#000000","identity":{"name":"X"},` + fields + `}]}`
	}
	one := `{"slug":"a","display_name":"A","color":"#000000","identity":{"name":"X"},"seats":[]}`
	cases := map[string]struct{ raw, want string }{
		"not json":                 {`{`, "decode"},
		"old format":               {`{"format":"aos.roles.v1","roles":[]}`, "unsupported contract"},
		"no roles":                 {`{"format":"aos.roles.v2","roles":[]}`, "empty"},
		"unsafe slug":              {strings.Replace(role(`"seats":[]`), `"slug":"a"`, `"slug":"../a"`, 1), "unsafe"},
		"duplicate role":           {`{"format":"aos.roles.v2","roles":[` + one + `,` + one + `]}`, "twice"},
		"no display name":          {strings.Replace(role(`"seats":[]`), `"display_name":"A"`, `"display_name":" "`, 1), "display name"},
		"bad color":                {strings.Replace(role(`"seats":[]`), `#000000`, `green`, 1), "#rrggbb"},
		"no identity":              {strings.Replace(role(`"seats":[]`), `"name":"X"`, `"name":""`, 1), "identity name"},
		"seat without key":         {role(`"seats":[{"harness":"claude","name":"X"}]`), "seat with no key"},
		"duplicate seat":           {role(`"seats":[{"key":"c","harness":"claude","name":"X"},{"key":"c","harness":"codex","name":"X"}]`), "twice"},
		"unknown tab":              {role(`"seats":[],"opens_on":"files"`), "opens_on"},
		"extra role field":         {role(`"seats":[],"skill":"role-a"`), "decode"},
		"denied tool with a comma": {role(`"seats":[],"denied_tools":["One,Two"]`), "bare tool name"},
		"empty denied tool":        {role(`"seats":[],"denied_tools":[""]`), "bare tool name"},
		"auto memory not a bool":   {role(`"seats":[],"auto_memory":"yes"`), "decode"},
		"two word adjective":       {strings.Replace(role(`"seats":[]`), `"roles"`, `"identity_adjectives":["Very Calm"],"roles"`, 1), "one word"},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Parse([]byte(testCase.raw))
			if err == nil || !strings.Contains(err.Error(), testCase.want) {
				t.Fatalf("err = %v, want one saying %q", err, testCase.want)
			}
		})
	}
}

// The shipped file goes through its own loader, which is what holds its content.
func TestEmbeddedRolesLoad(t *testing.T) {
	if _, err := Load(); err != nil {
		t.Fatalf("the shipped roles.json does not load: %v", err)
	}
}

func TestDeniedToolsReadsOneRolesListAndCopiesIt(t *testing.T) {
	document, err := Parse([]byte(`{"format":"aos.roles.v2","roles":[
		{"slug":"a","display_name":"A","color":"#000000","identity":{"name":"X"},"denied_tools":["One","mcp__two"],"seats":[]},
		{"slug":"b","display_name":"B","color":"#000000","identity":{"name":"Y"},"seats":[]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	got := document.DeniedTools("a")
	if !slices.Equal(got, []string{"One", "mcp__two"}) {
		t.Fatalf("a = %v", got)
	}
	got[0] = "Changed"
	if document.DeniedTools("a")[0] != "One" {
		t.Error("a caller edit reached the loaded list")
	}
	if document.DeniedTools("b") != nil || document.DeniedTools("archived") != nil {
		t.Error("a role with no list, or one the file lacks, carries no denials")
	}
}

func TestAutoMemoryReadsOneRolesFlag(t *testing.T) {
	document, err := Parse([]byte(`{"format":"aos.roles.v2","roles":[
		{"slug":"a","display_name":"A","color":"#000000","identity":{"name":"X"},"auto_memory":true,"seats":[]},
		{"slug":"b","display_name":"B","color":"#000000","identity":{"name":"Y"},"seats":[]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if !document.AutoMemory("a") {
		t.Error("a role that sets the flag keeps auto memory")
	}
	if document.AutoMemory("b") || document.AutoMemory("archived") {
		t.Error("a role that leaves the flag out, or one the file lacks, has auto memory off")
	}
}
