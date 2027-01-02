package main

import (
	"os"
	"syscall"
)

// fileOwner is the uid that owns a file, -1 when the platform does not say.
func fileOwner(info os.FileInfo) int {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return int(stat.Uid)
	}
	return -1
}
