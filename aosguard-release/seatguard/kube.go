//go:build unix

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The operator's home, when a launch stages a session HOME over it.
const operatorHomeEnv = "AOS_NATIVE_CANONICAL_HOME"

// The flags that choose a credential, and the config directive each is held to.
var credentialFlags = map[string]string{
	"--kubeconfig": "path", "--context": "context", "--kube-context": "context", "--user": "user",
}

type choice struct{ kind, value string }

// selection is every credential flag before any "--".
func selection(args []string) []choice {
	var found []choice
	for i := 0; i < len(args) && args[i] != "--"; i++ {
		flag, value, equals := strings.Cut(args[i], "=")
		kind, ok := credentialFlags[flag]
		if !ok {
			continue
		}
		if !equals && i+1 < len(args) {
			i++
			value = args[i]
		}
		if value != "" {
			found = append(found, choice{kind, value})
		}
	}
	return found
}

// expanded is every real path a configured or named path can mean, across both homes.
func expanded(path string) []string {
	rest, underHome := strings.CutPrefix(path, "~/")
	if !underHome {
		return []string{realpath(path)}
	}
	var all []string
	for _, home := range []string{os.Getenv("HOME"), os.Getenv(operatorHomeEnv)} {
		if home == "" {
			continue
		}
		if filepath.IsAbs(rest) {
			all = append(all, realpath(rest))
		} else {
			all = append(all, realpath(strings.TrimSuffix(home, "/")+"/"+rest))
		}
	}
	return all
}

// namedFiles are the kubeconfigs a call names, or the default one when it names none.
func namedFiles(chosen []choice) []string {
	var named []string
	for _, c := range chosen {
		if c.kind == "path" {
			named = append(named, c.value)
		}
	}
	for _, p := range strings.Split(os.Getenv("KUBECONFIG"), ":") {
		if p != "" {
			named = append(named, p)
		}
	}
	home := os.Getenv("HOME")
	if len(named) > 0 || home == "" {
		return named
	}
	fallback := filepath.Join(home, ".kube", "config")
	if _, err := os.Stat(fallback); err != nil {
		return nil
	}
	return []string{fallback}
}

// resolvedUser is the kubeconfig user the call would authenticate as, or "". `config
// view` contacts nothing, and it catches a copied or renamed admin file.
func resolvedUser(chosen []choice) string {
	real := realAfterOurs("kubectl")
	if real == "" {
		return ""
	}
	// argv[0] stays `kubectl`, which a multicall binary such as k3s dispatches on.
	argv := []string{"kubectl", "config", "view", "--minify", "-o", "jsonpath={.contexts[0].context.user}"}
	for _, c := range chosen {
		switch c.kind {
		case "path":
			argv = append(argv, "--kubeconfig", c.value)
		case "context":
			argv = append(argv, "--context", c.value)
		}
	}
	out, ok := output(real, argv)
	if !ok {
		return ""
	}
	return strings.TrimSpace(out)
}

// adminCredential is what makes this call an admin one, in words, or "".
func adminCredential(config map[string][]string, tool string, args []string) string {
	chosen := selection(args)
	hasContext := slices.ContainsFunc(chosen, func(c choice) bool { return c.kind == "context" })
	if env := os.Getenv("HELM_KUBECONTEXT"); tool == "helm" && env != "" && !hasContext {
		chosen = append(chosen, choice{"context", env})
	}
	var admin []string
	for _, p := range config["path"] {
		admin = append(admin, expanded(p)...)
	}
	for _, name := range namedFiles(chosen) {
		if slices.ContainsFunc(expanded(name), func(p string) bool { return slices.Contains(admin, p) }) {
			return name + " is an admin kubeconfig"
		}
	}
	for _, c := range chosen {
		if c.kind != "path" && slices.Contains(config[c.kind], c.value) {
			return fmt.Sprintf("%s is an admin %s", c.value, c.kind)
		}
	}
	if len(config["user"]) > 0 {
		if name := resolvedUser(chosen); slices.Contains(config["user"], name) {
			return "it would authenticate as the admin user " + name
		}
	}
	return ""
}

func kubeRefusal(tool string, args []string) (string, error) {
	path := configPath("kube-guard.txt")
	lines, found, err := readConfig(path)
	if err != nil {
		// A config that is there and unreadable is a broken install, not no policy.
		return fmt.Sprintf("the config at %s cannot be read, so no credential can be ruled out", path), nil
	}
	if !found {
		return "", nil
	}
	config := map[string][]string{}
	for _, line := range lines {
		config[line.key] = append(config[line.key], line.value)
	}
	role := os.Getenv(roleEnv)
	if slices.Contains(config["role"], role) {
		return "", nil
	}
	what := adminCredential(config, tool, args)
	if what == "" {
		return "", nil
	}
	text := strings.Join(config["message"], " ")
	if text == "" {
		text = fmt.Sprintf("Admin cluster credentials are for these roles: %s.",
			strings.Join(config["role"], ", "))
	}
	return fmt.Sprintf("%s and this seat's role is %s. %s", what, orUnknown(role), text), nil
}
