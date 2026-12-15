package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
)

// nodeEnv replaces the kernel's boot id as what says which machine a daemon runs on.
// Daemons given one value show as one host, and a unique value keeps one apart.
const nodeEnv = "ATERM_NODE"

const nodeKeyBytes = 8

// nodeKey names this machine to clients and peers, empty when nothing can (COI-5053).
// A container reads its host's boot id, and often has no /etc/machine-id.
func nodeKey(override string) string {
	source, id := "name", strings.TrimSpace(override)
	if id == "" {
		source, id = "boot", strings.TrimSpace(bootID())
	}
	if id == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("treehouse.node." + source + ":" + id))
	return hex.EncodeToString(sum[:nodeKeyBytes])
}

// peerNode is a key another daemon sent, held to the shape nodeKey makes.
func peerNode(key string) string {
	if raw, err := hex.DecodeString(key); err != nil || len(raw) != nodeKeyBytes {
		return ""
	}
	return key
}

// containerMarks are the files Docker and Podman leave in a container.
var containerMarks = []string{"/.dockerenv", "/run/.containerenv"}

// inContainer says the machine's name belongs to a daemon outside this one.
func inContainer() bool {
	if os.Getenv("KUBERNETES_SERVICE_HOST") != "" {
		return true
	}
	for _, mark := range containerMarks {
		if _, err := os.Stat(mark); err == nil {
			return true
		}
	}
	return false
}
