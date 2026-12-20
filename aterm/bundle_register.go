package main

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

var lsregisterPath = "/System/Library/Frameworks/CoreServices.framework/Versions/A" +
	"/Frameworks/LaunchServices.framework/Versions/A/Support/lsregister"

// LaunchServices keeps the record it already had, so a bundle rewritten in place
// can go on launching under the old architecture (COI-76). Best effort.
func registerBundle(ctx context.Context, writer io.Writer, path string) {
	output, err := exec.CommandContext(ctx, lsregisterPath, "-f", "-R", path).CombinedOutput()
	if err != nil {
		_, _ = fmt.Fprintf(writer, "not re-registered with LaunchServices: %s: %v %s\n",
			path, err, strings.TrimSpace(string(output)))
	}
}
