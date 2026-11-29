package main

import (
	"time"

	"golang.org/x/sys/unix"
)

// readHostUptime is the time since kern.boottime.
func readHostUptime() (time.Duration, bool) {
	boot, err := unix.SysctlTimeval("kern.boottime")
	if err != nil {
		return 0, false
	}
	return time.Since(time.Unix(boot.Unix())), true
}
