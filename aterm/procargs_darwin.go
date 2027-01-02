package main

import (
	"bytes"
	"encoding/binary"
	"errors"

	"golang.org/x/sys/unix"
)

// processArgs is a process's argv, from the kern.procargs2 sysctl: an int32 argc, the
// executable path, nul padding, then argc nul-terminated arguments.
func processArgs(pid int) ([]string, error) {
	raw, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return nil, err
	}
	if len(raw) < 4 {
		return nil, errors.New("kern.procargs2 is short")
	}
	argc := int(binary.LittleEndian.Uint32(raw[:4]))
	rest := raw[4:]
	if end := bytes.IndexByte(rest, 0); end >= 0 {
		rest = bytes.TrimLeft(rest[end:], "\x00")
	}
	var args []string
	for _, part := range bytes.Split(rest, []byte{0}) {
		if len(args) == argc {
			break
		}
		args = append(args, string(part))
	}
	return args, nil
}
