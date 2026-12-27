package main

import (
	"fmt"
	"os/exec"
	"strings"
)

// macVPNService is the name the Tailscale GUI gives its VPN configuration.
const macVPNService = "Tailscale"

// readVPNStatus is the first line of `scutil --nc status`, which reads the
// macOS VPN state without touching Tailscale, whose CLI starts a down VPN.
func readVPNStatus() (string, error) {
	output, err := exec.Command("scutil", "--nc", "status", macVPNService).Output()
	if err != nil {
		return "", fmt.Errorf("scutil --nc status: %w", err)
	}
	first, _, _ := strings.Cut(string(output), "\n")
	return first, nil
}

// platformTailnetGate counts a failed read as down: waiting costs a retry.
func platformTailnetGate() error {
	first, err := readVPNStatus()
	if err != nil {
		return err
	}
	return vpnGate(first)
}

// platformTailnetState counts a failed read as unknown, since a page that
// hears "down" tells a person to turn Tailscale on.
func platformTailnetState() string {
	first, err := readVPNStatus()
	if err != nil {
		return tailnetUnknown
	}
	return vpnState(first)
}
