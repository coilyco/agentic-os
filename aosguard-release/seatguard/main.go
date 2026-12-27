//go:build unix

// Command seatguard is the guarded kubectl, helm, ssh, scp and sftp (COI-5451).
// It is installed under those names. See the tooling-aosguard shim references.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

const roleEnv = "AGENT_GIT_ATTRIBUTION_ROLE"

type guard struct {
	layer, ref string
	real       func(tool string) string
	// refusal is why the call is refused, or "" to run it.
	refusal func(tool string, args []string) (string, error)
}

var guards = map[string]guard{}

func init() {
	kube := guard{"kube", "COI-4923", realAfterOurs, kubeRefusal}
	ssh := guard{"ssh", "COI-4819", realBesideOurs, sshRefusal}
	for _, tool := range []string{"kubectl", "helm"} {
		guards[tool] = kube
	}
	for _, tool := range []string{"ssh", "scp", "sftp"} {
		guards[tool] = ssh
	}
}

func main() {
	if len(os.Args) > 0 && os.Args[0] == spanSender {
		sendSpan(os.Stdin)
		return
	}
	os.Exit(run(invokedAs(), os.Args[1:], os.Stderr))
}

// invokedAs is the tool name in argv[0], else the file name we were installed as.
func invokedAs() string {
	name := filepath.Base(os.Args[0])
	if _, ok := guards[name]; ok {
		return name
	}
	if self, err := os.Executable(); err == nil {
		return filepath.Base(self)
	}
	return name
}

func run(tool string, args []string, stderr io.Writer) int {
	g, ok := guards[tool]
	if !ok {
		fmt.Fprintf(stderr, "seat guard: %s is not a tool it fronts\n", tool)
		return 2
	}
	real := g.real(tool)
	if real == "" {
		fmt.Fprintf(stderr, "%s: no real %s on PATH\n", tool, tool)
		return 127
	}
	reason, err := g.refusal(tool, args)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", tool, err)
		return 1
	}
	if reason != "" {
		fmt.Fprintf(stderr, "%s: refused by umbra %s guard, %s (%s)\n", tool, g.layer, reason, g.ref)
		verb := ""
		if g.layer == "kube" {
			at := slices.IndexFunc(args, func(a string) bool { return !strings.HasPrefix(a, "-") })
			if at >= 0 {
				verb = args[at]
			}
		}
		emitSpan(g.layer, classify(g.layer, reason), tool, verb)
		return 2
	}
	// PATH keeps the guard, so a call this one starts meets it too.
	err = syscall.Exec(real, append([]string{tool}, args...), os.Environ())
	fmt.Fprintf(stderr, "%s: %v\n", tool, err)
	return 126
}
