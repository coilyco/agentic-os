package main

import (
	"fmt"
	"slices"
	"strings"
)

// hostAliasesEnv maps a name typed after `@` to a daemon host, `alias=host` pairs
// comma-separated. Operator-local, and unset means no alias (COI-6009).
const hostAliasesEnv = "ATERM_HOST_ALIASES"

// hostResolveFeature is how a client knows the daemon answers a host_resolve.
const hostResolveFeature = "host-resolve"

// hostRoute is where a `name@host` target goes, answered to a host_resolve.
type hostRoute struct {
	Typed string `json:"typed"`
	// Host is the daemon host the target reaches, empty for a target with no `@`.
	Host string `json:"host,omitempty"`
	// Alias is true when Host came from the operator's alias map.
	Alias bool `json:"alias,omitempty"`
	// Where is "this host" or "linked".
	Where string `json:"where"`
}

// parseHostAliases refuses a misspelled entry at startup, where it would otherwise
// name a host nobody can reach without saying why.
func parseHostAliases(entries []string) (map[string]string, error) {
	aliases := map[string]string{}
	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		alias, host, ok := strings.Cut(entry, "=")
		alias, host = strings.ToLower(strings.TrimSpace(alias)), strings.TrimSpace(host)
		if !ok || !hostAliasWord(alias) || !hostAliasWord(host) {
			return nil, fmt.Errorf("%s: %q should read alias=host, each a host name", hostAliasesEnv, entry)
		}
		if previous, seen := aliases[alias]; seen && !strings.EqualFold(previous, host) {
			return nil, fmt.Errorf("%s: %q names both %q and %q", hostAliasesEnv, alias, previous, host)
		}
		aliases[alias] = host
	}
	return aliases, nil
}

// hostAliasWord is a bare host name: letters, digits, dots and hyphens.
func hostAliasWord(word string) bool {
	if word == "" {
		return false
	}
	for _, r := range word {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '.') {
			return false
		}
	}
	return true
}

// resolveHost is the daemon host a typed `@host` names. A name that already is this
// node or a linked host stays itself, so an alias cannot shadow a real host.
func (d *daemon) resolveHost(host string) string {
	target, aliased := d.hostAliases[strings.ToLower(strings.TrimSuffix(host, "."))]
	if !aliased || d.isThisNode(host) || d.mesh.link(host) != nil {
		return host
	}
	return target
}

// hostRouteFrame answers where a target goes without sending anything, so a dry run
// shows the resolved host and an unknown one fails as a send would.
func (d *daemon) hostRouteFrame(cl *client, message frame) error {
	name, host, addressed := strings.Cut(message.Target, "@")
	route := hostRoute{Typed: message.Target, Where: "this host"}
	if addressed {
		if name == "" || host == "" {
			return withExit(exitUsage, fmt.Errorf("%q should read name@host", message.Target))
		}
		resolved := d.resolveHost(host)
		route.Alias = !strings.EqualFold(resolved, host)
		route.Host = resolved
		if !d.isThisNode(resolved) {
			link := d.linkTo(host)
			if link == nil {
				return d.noLink(host)
			}
			route.Host, route.Where = link.host, "linked"
		}
	}
	return cl.c.write(frame{Type: "host_route", ID: message.ID, HostRoute: &route})
}

// hostRouteOf asks the daemon where target goes.
func hostRouteOf(target string) (hostRoute, error) {
	c, err := dialDaemon(false)
	if err != nil {
		return hostRoute{}, withExit(exitMissing, err)
	}
	defer c.Close()
	if !slices.Contains(c.features, hostResolveFeature) {
		return hostRoute{}, fmt.Errorf("the running treehouse daemon predates host resolution and would send for real. " +
			"It restarts on the upgraded binary after five idle minutes")
	}
	reply, err := c.request(frame{Type: "host_resolve", Target: target})
	if err != nil {
		if reply.Code != 0 {
			return hostRoute{}, withExit(reply.Code, err)
		}
		return hostRoute{}, err
	}
	if reply.HostRoute == nil {
		return hostRoute{}, fmt.Errorf("the daemon answered a host_resolve with no route")
	}
	return *reply.HostRoute, nil
}

// describeHostRoute is one line for the terminal.
func describeHostRoute(route hostRoute) string {
	if route.Host == "" {
		return fmt.Sprintf("%s -> this host", route.Typed)
	}
	via := route.Where
	if route.Alias {
		via = "alias, " + via
	}
	return fmt.Sprintf("%s -> %s (%s)", route.Typed, route.Host, via)
}
