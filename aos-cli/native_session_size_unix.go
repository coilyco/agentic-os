//go:build !windows

package main

import (
	"io/fs"
	"syscall"
)

type nativeFileID struct{ dev, inode uint64 }

// nativeDiskUsage is what a file takes on disk, and its identity when names share it.
func nativeDiskUsage(info fs.FileInfo) (int64, nativeFileID, bool) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return info.Size(), nativeFileID{}, false
	}
	// Dev is 32 bits on darwin and 64 on linux.
	id := nativeFileID{dev: uint64(stat.Dev), inode: uint64(stat.Ino)} //nolint:unconvert
	return stat.Blocks * 512, id, !info.IsDir() && stat.Nlink > 1
}
