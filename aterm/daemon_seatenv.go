package main

import (
	"os"
	"strings"
)

// seatEnvNamesEnv lists the variables a seat takes from the daemon when its launcher's
// environment lacks them, such as a credential only the host holds (COI-4631).
const seatEnvNamesEnv = "ATERM_SEAT_ENV"

// withSeatEnv fills the daemon's configured seat variables into a seat's environment.
// A value the launcher sent wins, and one the daemon does not hold adds nothing.
func (d *daemon) withSeatEnv(environ []string) []string {
	out := environ
	for _, name := range d.seatEnv {
		value := os.Getenv(name)
		if name == "" || strings.Contains(name, "=") || value == "" || envValue(out, name) != "" {
			continue
		}
		kept := make([]string, 0, len(out)+1)
		for _, entry := range out {
			if key, _, _ := strings.Cut(entry, "="); key != name {
				kept = append(kept, entry)
			}
		}
		out = append(kept, name+"="+value)
	}
	return out
}
