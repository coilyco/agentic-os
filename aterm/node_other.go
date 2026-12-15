//go:build !darwin && !linux

package main

func bootID() string { return "" }
