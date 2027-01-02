package main

import "github.com/coilyco/agentic-os/aos-cli/roles"

// roleTable reads through deps so a test can supply its own list. Nil reads the
// embedded roles.json, which aos-cli/roles owns. docs/aterm-roles.md.
func (d commandDeps) roleTable() (roles.Document, error) {
	if d.roles != nil {
		return d.roles()
	}
	return roles.Load()
}
