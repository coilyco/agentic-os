package main

import (
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
)

func TestSeatUserSetsTheCredentialAndKeepsTheRest(t *testing.T) {
	attr := (&seatUser{uid: 1001, gid: 2002}).attr(&syscall.SysProcAttr{Setsid: true})
	if attr.Credential == nil || attr.Credential.Uid != 1001 || attr.Credential.Gid != 2002 {
		t.Fatalf("Credential = %+v, want uid 1001 gid 2002", attr.Credential)
	}
	if !slices.Equal(attr.Credential.Groups, []uint32{2002}) {
		t.Errorf("Groups = %v, want only the seat's gid", attr.Credential.Groups)
	}
	if !attr.Setsid {
		t.Error("the base attributes were dropped")
	}
}

func TestSeatUserNeedsARootDaemon(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root")
	}
	if err := seatUserSupported(); err == nil || !strings.Contains(err.Error(), "root") {
		t.Errorf("seatUserSupported() = %v, want an error naming root", err)
	}
}
