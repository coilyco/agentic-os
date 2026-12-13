// Package kubectlread picks the kubeconfig an `aosguard ops kubectl` read uses.
//
// A context with its own file at ~/.kube/aosguard-read/<context>.yaml is read as
// that identity, so a read never waits on the operator's login (COI-4594).
package kubectlread

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The verbs kubectl.kdl grants that only read. `diff` and `config` keep the caller's own.
var reads = [][]string{
	{"get"}, {"describe"}, {"logs"}, {"events"}, {"top"}, {"explain"},
	{"api-resources"}, {"api-versions"}, {"cluster-info"}, {"version"},
	{"rollout", "status"}, {"rollout", "history"},
}

// Kubeconfig is the file aosguard's args should read with, or "" to change nothing.
func Kubeconfig(args []string, getenv func(string) string) string {
	if len(args) < 2 || args[0] != "ops" || args[1] != "kubectl" || getenv("KUBECONFIG") != "" {
		return ""
	}
	rest := args[2:]
	isRead := slices.ContainsFunc(reads, func(verb []string) bool {
		return len(rest) >= len(verb) && slices.Equal(rest[:len(verb)], verb)
	})
	context := contextOf(rest)
	// A context naming a path is never looked up.
	if !isRead || context == "" || strings.HasPrefix(context, ".") || strings.ContainsAny(context, `/\`) {
		return ""
	}
	// A session's HOME may be a temporary shadow of the real one.
	home := getenv("AOS_NATIVE_CANONICAL_HOME")
	if home == "" {
		found, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		home = found
	}
	path := filepath.Join(home, ".kube", "aosguard-read", context+".yaml")
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return path
}

// contextOf is the --context kubectl will act on, which is the last one given.
func contextOf(args []string) string {
	context := ""
	for index, arg := range args {
		if value, found := strings.CutPrefix(arg, "--context="); found {
			context = value
		} else if arg == "--context" && index+1 < len(args) {
			context = args[index+1]
		}
	}
	return context
}
