package main

import (
	"maps"
	"slices"
	"strings"
)

// pushCredentialEnv are the variables a forge client reads a token from.
var pushCredentialEnv = []string{"GH_TOKEN", "GITHUB_TOKEN"}

// pushCredentialPaths are container paths where a mounted file is a push credential.
var pushCredentialPaths = []string{"/.git-credentials", "/.ssh/", "/.config/gh/"}

// noPushAuthEnv rides as container env, because an image pinning an older aos
// rejects an unknown entry flag and ignores an unknown variable.
const noPushAuthEnv = "AOS_NO_PUSH_AUTH"

const pushAuthNotice = "aos: no Git push credential reaches this seat, so a push from it will fail. " +
	"Commit here and land the work from a host session."

// launchCarriesPushAuth reads the plan's own inputs: the variables it forwards
// or pins and the files it mounts, which is everything the container is handed.
func launchCarriesPushAuth(opts launchOptions) bool {
	for _, key := range append(slices.Clone(opts.ForwardedEnvs), slices.Collect(maps.Keys(opts.PinnedEnvs))...) {
		if slices.Contains(pushCredentialEnv, key) {
			return true
		}
	}
	for _, mount := range opts.AuthMounts {
		for _, fragment := range pushCredentialPaths {
			if strings.Contains(mount.ContainerPath, fragment) {
				return true
			}
		}
	}
	return false
}

// pushAuthWarning is the notice for a launch whose plan carries no push credential.
func pushAuthWarning(opts launchOptions) string {
	if launchCarriesPushAuth(opts) {
		return ""
	}
	return pushAuthNotice
}
