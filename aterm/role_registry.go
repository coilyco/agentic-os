package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// rolesFormat names roles.json, a name registry of slug, display name and color.
// Seats, identity and purpose still come from the catalogue. docs/aterm.md.
const rolesFormat = "aos.roles.v1"

//go:embed roles.json
var embeddedRoles []byte

type registryRole struct {
	Slug        string `json:"slug"`
	DisplayName string `json:"display_name"`
	Color       string `json:"color"`
	// OpensOn is the tab a client opens the role's seats on. Absent leaves it to the client.
	OpensOn string `json:"opens_on,omitempty"`
}

// opensOnTabs are the values a registry role may name. A client opens only those it has.
var opensOnTabs = []string{"messages", "views", "browser", "terminal"}

var registryColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// loadRoleRegistry is the one loader of roles.json.
func loadRoleRegistry() ([]registryRole, error) {
	return parseRoleRegistry(embeddedRoles)
}

func parseRoleRegistry(raw []byte) ([]registryRole, error) {
	var document struct {
		Format string         `json:"format"`
		Roles  []registryRole `json:"roles"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&document); err != nil {
		return nil, fmt.Errorf("decode the role list: %w", err)
	}
	if document.Format != rolesFormat {
		return nil, fmt.Errorf("the role list has unsupported contract %q", document.Format)
	}
	if len(document.Roles) == 0 {
		return nil, fmt.Errorf("the role list is empty")
	}
	seen := map[string]bool{}
	for _, role := range document.Roles {
		switch {
		case !safeRoleSlug(role.Slug):
			return nil, fmt.Errorf("the role list has unsafe role %q", role.Slug)
		case seen[role.Slug]:
			return nil, fmt.Errorf("the role list names %q twice", role.Slug)
		case strings.TrimSpace(role.DisplayName) == "":
			return nil, fmt.Errorf("the role list gives %q no display name", role.Slug)
		case !registryColor.MatchString(role.Color):
			return nil, fmt.Errorf("the role list gives %q color %q, want #rrggbb", role.Slug, role.Color)
		case role.OpensOn != "" && !slices.Contains(opensOnTabs, role.OpensOn):
			return nil, fmt.Errorf("the role list gives %q opens_on %q, want one of %v", role.Slug, role.OpensOn, opensOnTabs)
		}
		seen[role.Slug] = true
	}
	return document.Roles, nil
}

// roleRegistry reads through deps so a test can supply its own list.
func (d commandDeps) roleRegistry() ([]registryRole, error) {
	if d.roles != nil {
		return d.roles()
	}
	return loadRoleRegistry()
}
