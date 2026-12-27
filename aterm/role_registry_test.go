package main

import (
	"strings"
	"testing"
)

func TestParseRoleRegistryReadsSlugNameAndColorInOrder(t *testing.T) {
	roles, err := parseRoleRegistry([]byte(`{"format":"aos.roles.v1","roles":[
		{"slug":"b-role","display_name":"B Role","color":"#0a0b0c"},
		{"slug":"a-role","display_name":"A Role","color":"#FFEEDD"}]}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(roles) != 2 || roles[0].Slug != "b-role" || roles[1].DisplayName != "A Role" || roles[1].Color != "#FFEEDD" {
		t.Fatalf("roles = %+v, want both in file order", roles)
	}
}

func TestParseRoleRegistryRejectsWhatItCannotUse(t *testing.T) {
	cases := map[string]struct{ raw, want string }{
		"not json":        {`{`, "decode"},
		"wrong format":    {`{"format":"aos.roles.v2","roles":[{"slug":"a","display_name":"A","color":"#000000"}]}`, "unsupported contract"},
		"no roles":        {`{"format":"aos.roles.v1","roles":[]}`, "empty"},
		"unsafe slug":     {`{"format":"aos.roles.v1","roles":[{"slug":"../a","display_name":"A","color":"#000000"}]}`, "unsafe"},
		"duplicate":       {`{"format":"aos.roles.v1","roles":[{"slug":"a","display_name":"A","color":"#000000"},{"slug":"a","display_name":"B","color":"#000000"}]}`, "twice"},
		"no display name": {`{"format":"aos.roles.v1","roles":[{"slug":"a","display_name":" ","color":"#000000"}]}`, "display name"},
		"bad color":       {`{"format":"aos.roles.v1","roles":[{"slug":"a","display_name":"A","color":"green"}]}`, "#rrggbb"},
		"extra field":     {`{"format":"aos.roles.v1","roles":[{"slug":"a","display_name":"A","color":"#000000","seats":[]}]}`, "decode"},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := parseRoleRegistry([]byte(testCase.raw))
			if err == nil || !strings.Contains(err.Error(), testCase.want) {
				t.Fatalf("err = %v, want one saying %q", err, testCase.want)
			}
		})
	}
}

// The shipped file goes through its own loader, which is what holds its content.
func TestEmbeddedRoleRegistryLoads(t *testing.T) {
	if _, err := loadRoleRegistry(); err != nil {
		t.Fatalf("the shipped roles.json does not load: %v", err)
	}
}
