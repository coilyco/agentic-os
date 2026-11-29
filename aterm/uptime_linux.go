package main

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// readHostUptime is the first field of /proc/uptime. A container reads its host's.
func readHostUptime() (time.Duration, bool) {
	raw, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0, false
	}
	seconds, err := strconv.ParseFloat(strings.Fields(string(raw) + " 0")[0], 64)
	if err != nil {
		return 0, false
	}
	return time.Duration(seconds * float64(time.Second)), true
}
