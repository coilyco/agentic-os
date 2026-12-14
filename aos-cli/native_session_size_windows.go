//go:build windows

package main

import "io/fs"

type nativeFileID struct{}

// nativeDiskUsage reads a file's length, since Windows reports no blocks or links here.
func nativeDiskUsage(info fs.FileInfo) (int64, nativeFileID, bool) {
	if info.IsDir() {
		return 0, nativeFileID{}, false
	}
	return info.Size(), nativeFileID{}, false
}
