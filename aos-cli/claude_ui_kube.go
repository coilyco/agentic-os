package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// claudeUIEnv mirrors agent-compose nativeui: only the live-backend owners keep
// the host's cluster credential. docs/native-claude-credentials.md
func claudeUIEnv(snapshot claudeUISnapshot, roleName, home string) map[string]string {
	boundary := snapshot.Boundaries["modify-live-backend"]
	if roleName != "" && (boundary.Owner == roleName || slices.Contains(boundary.CoOwners, roleName)) {
		return nil
	}
	return map[string]string{"KUBECONFIG": claudeUIReadOnlyKubeconfig(home)}
}

// claudeUIReadOnlyKubeconfig joins the read-only files in name order. With none it
// names the null device, since an empty value falls back to the admin file.
func claudeUIReadOnlyKubeconfig(home string) string {
	if home == "" {
		return os.DevNull
	}
	dir := filepath.Join(home, ".kube", "aosguard-read")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return os.DevNull
	}
	files := []string{}
	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".yaml" {
			files = append(files, filepath.Join(dir, entry.Name()))
		}
	}
	if len(files) == 0 {
		return os.DevNull
	}
	return strings.Join(files, string(os.PathListSeparator))
}

// claudeUIOperatorHome is the host's home, not a session's staged one.
func claudeUIOperatorHome() string {
	if home := strings.TrimSpace(os.Getenv(nativeCanonicalHomeEnv)); home != "" {
		return home
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}
