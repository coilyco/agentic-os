// Package roles is the one loader of roles.json, the live roles and the seats and
// identity each one launches with. aos and the treehouse daemon both import it.
//
// One file rather than a name list beside a seats table: every field is read together
// per role, and a second file would need a join that can only fail. It lives here
// rather than under aterm/ because aos-cli cannot import aterm (aterm imports aos-cli)
// and go:embed cannot reach outside its own package directory. docs/aterm-roles.md.
package roles

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Format names the shape of roles.json.
const Format = "aos.roles.v2"

//go:embed roles.json
var embedded []byte

type Document struct {
	Format string `json:"format"`
	// IdentityAdjectives are the words a seat takes before its role's identity name.
	IdentityAdjectives []string `json:"identity_adjectives,omitempty"`
	Roles              []Role   `json:"roles"`
}

type Role struct {
	Slug        string   `json:"slug"`
	DisplayName string   `json:"display_name"`
	Color       string   `json:"color"`
	Purpose     string   `json:"purpose"`
	Identity    Identity `json:"identity"`
	// PinnedByDefault says a client starts the role's seats pinned. Absent reads false.
	PinnedByDefault bool `json:"pinned_by_default,omitempty"`
	// OpensOn is the tab a client opens the role's seats on. Absent leaves it to the client.
	OpensOn string `json:"opens_on,omitempty"`
	// DeniedTools are tool names a Claude or goose launch of this role removes, in Claude's
	// spelling, added to the host's own denials. docs/aterm-roles.md.
	DeniedTools []string `json:"denied_tools,omitempty"`
	// AutoMemory turns Claude's auto memory on for this role. Absent reads false, and
	// the memory directory is then denied. docs/aterm-roles.md.
	AutoMemory bool   `json:"auto_memory,omitempty"`
	Seats      []Seat `json:"seats"`
}

// OpensOnTabs are the values OpensOn may take. A client opens only the tabs it has.
var OpensOnTabs = []string{"messages", "views", "browser", "terminal"}

type Identity struct {
	Name     string `json:"name"`
	Pronouns string `json:"pronouns,omitempty"`
}

// Seat lists a harness the role names whether or not `agent-compose launch` can start
// it, so a role keeps every seat it has. The launcher decides which are native.
type Seat struct {
	Key      string `json:"key"`
	Harness  string `json:"harness"`
	Name     string `json:"name"`
	Pronouns string `json:"pronouns,omitempty"`
	Tier     string `json:"tier,omitempty"`
}

// DeniedTools returns a copy of the role's denied tools. A role the list lacks has none.
func (d Document) DeniedTools(slug string) []string {
	for _, role := range d.Roles {
		if role.Slug == slug {
			return slices.Clone(role.DeniedTools)
		}
	}
	return nil
}

// AutoMemory reports whether the role keeps auto memory. A role the list lacks is off.
func (d Document) AutoMemory(slug string) bool {
	for _, role := range d.Roles {
		if role.Slug == slug {
			return role.AutoMemory
		}
	}
	return false
}

// Slugs returns the live role slugs in file order.
func (d Document) Slugs() []string {
	slugs := make([]string, 0, len(d.Roles))
	for _, role := range d.Roles {
		slugs = append(slugs, role.Slug)
	}
	return slugs
}

var (
	slugPattern  = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// Load reads the embedded roles.json.
func Load() (Document, error) {
	return Parse(embedded)
}

// Parse refuses a file it cannot use whole, so a typo fails at load and not at launch.
func Parse(raw []byte) (Document, error) {
	var document Document
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&document); err != nil {
		return Document{}, fmt.Errorf("decode the role list: %w", err)
	}
	if document.Format != Format {
		return Document{}, fmt.Errorf("the role list has unsupported contract %q", document.Format)
	}
	if len(document.Roles) == 0 {
		return Document{}, fmt.Errorf("the role list is empty")
	}
	for _, adjective := range document.IdentityAdjectives {
		if strings.TrimSpace(adjective) == "" || strings.Contains(adjective, " ") {
			return Document{}, fmt.Errorf("the role list has identity adjective %q, want one word", adjective)
		}
	}
	seen := map[string]bool{}
	for _, role := range document.Roles {
		if err := validateRole(role, seen); err != nil {
			return Document{}, err
		}
		seen[role.Slug] = true
	}
	return document, nil
}

func validateRole(role Role, seen map[string]bool) error {
	switch {
	case !slugPattern.MatchString(role.Slug):
		return fmt.Errorf("the role list has unsafe role %q", role.Slug)
	case seen[role.Slug]:
		return fmt.Errorf("the role list names %q twice", role.Slug)
	case strings.TrimSpace(role.DisplayName) == "":
		return fmt.Errorf("the role list gives %q no display name", role.Slug)
	case !colorPattern.MatchString(role.Color):
		return fmt.Errorf("the role list gives %q color %q, want #rrggbb", role.Slug, role.Color)
	case strings.TrimSpace(role.Identity.Name) == "":
		return fmt.Errorf("the role list gives %q no identity name", role.Slug)
	case role.OpensOn != "" && !slices.Contains(OpensOnTabs, role.OpensOn):
		return fmt.Errorf("the role list gives %q opens_on %q, want one of %v", role.Slug, role.OpensOn, OpensOnTabs)
	}
	// The launch joins these into one comma-separated flag, so a separator inside a
	// name would split it into two tools.
	for _, tool := range role.DeniedTools {
		if tool == "" || strings.ContainsAny(tool, ", \t\n") {
			return fmt.Errorf("the role list gives %q denied tool %q, want one bare tool name", role.Slug, tool)
		}
	}
	keys := map[string]bool{}
	for _, seat := range role.Seats {
		switch {
		case seat.Key == "" || seat.Harness == "" || strings.TrimSpace(seat.Name) == "":
			return fmt.Errorf("the role list gives %q a seat with no key, harness or name", role.Slug)
		case keys[seat.Key]:
			return fmt.Errorf("the role list gives %q seat %q twice", role.Slug, seat.Key)
		}
		keys[seat.Key] = true
	}
	return nil
}
