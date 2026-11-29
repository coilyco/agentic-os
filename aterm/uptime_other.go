//go:build !darwin && !linux

package main

import "time"

func readHostUptime() (time.Duration, bool) { return 0, false }
