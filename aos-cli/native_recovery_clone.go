package main

// A clone inside a shadow loses its objects with it, so its work is bundled into the
// state root. Design: references/dead-seats.md in tooling-aterm-client.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const nativeHeldRefRoot = "refs/aos/held"

// failNativeTree records why a checkout could not be saved. A clone keeps pointing at
// the bundle an earlier pass wrote.
func failNativeTree(runtime nativeRuntime, key, path string, tree nativeRecoveryTree, err error) nativeRecoveryTree {
	tree.Failed = err.Error()
	if info, statErr := os.Stat(filepath.Join(path, ".git")); statErr == nil && info.IsDir() {
		tree.Clone = true
	}
	if tree.Clone {
		tree.Bundle = latestNativeBundle(nativeBundleDir(runtime, key, tree.Relative))
	}
	return tree
}

// bundleNativeClone saves what only this clone holds.
func bundleNativeClone(ctx context.Context, runtime nativeRuntime, lease nativeLease, key, path string, tree *nativeRecoveryTree, untracked []string) error {
	git := func(args ...string) (string, error) { return nativeGitOut(ctx, path, nil, nil, args...) }
	tree.Origin = nativeDurableOrigin(ctx, runtime, lease, path)
	// Only history the origin still holds after a restart may stay out of the bundle.
	var onOrigin []string
	if tree.Origin != "" {
		onOrigin = []string{"--not", "--remotes=origin"}
	} else if shallow, err := git("rev-parse", "--is-shallow-repository"); err != nil || shallow == "true" {
		return errors.Join(errors.New("a shallow clone with no origin outside the shadow cannot be bundled"), err)
	}
	ahead := func(revision string) (int, error) {
		count, err := git(append([]string{"rev-list", "--count", revision}, onOrigin...)...)
		if err != nil {
			return 0, err
		}
		return strconv.Atoi(count)
	}
	var err error
	if tree.Unpushed, err = ahead(tree.Head); err != nil {
		return err
	}
	var take []string
	branches, err := git("for-each-ref", "--format=%(refname)", "refs/heads")
	if err != nil {
		return err
	}
	for _, ref := range strings.Fields(branches) {
		count, err := ahead(ref)
		if err != nil {
			return err
		}
		if count == 0 {
			continue
		}
		take = append(take, ref)
		if name := strings.TrimPrefix(ref, "refs/heads/"); name != tree.Branch {
			tree.Branches = append(tree.Branches, name)
		}
	}
	held := nativeHeldRefRoot + strings.TrimPrefix(nativeWIPRef(key, tree.Relative), nativeWIPRefRoot)
	if err := dropNativeRefs(ctx, path, held); err != nil {
		return err
	}
	hold := func(name, commit string) error {
		ref := held + "/" + name
		take = append(take, ref)
		_, err := git("update-ref", ref, commit)
		return err
	}
	if tree.Branch == "" && tree.Unpushed > 0 {
		if err := hold("head", tree.Head); err != nil {
			return err
		}
	}
	stashes, err := git("stash", "list", "--format=%H")
	if err != nil {
		return err
	}
	for index, commit := range strings.Fields(stashes) {
		name := "stash-" + strconv.Itoa(index)
		if err := hold(name, commit); err != nil {
			return err
		}
		tree.Stashes = append(tree.Stashes, held+"/"+name)
	}
	ref := nativeWIPRef(key, tree.Relative)
	if tree.Dirty > 0 {
		if tree.Skipped, err = commitNativeSnapshot(ctx, runtime, path, ref, tree.Head, untracked); err != nil {
			return err
		}
		tree.Ref = ref
		take = append(take, ref)
	} else if _, err := git("update-ref", "-d", ref); err != nil {
		return err
	}
	if len(take) == 0 {
		return nil
	}
	tree.Bundle, err = writeNativeBundle(ctx, path, nativeBundleDir(runtime, key, tree.Relative), take, onOrigin)
	return err
}

// writeNativeBundle names the file by what went into it, so an idle clone is not
// rewritten and a pass that dies midway leaves the previous file whole.
func writeNativeBundle(ctx context.Context, path, directory string, take, onOrigin []string) (string, error) {
	state, err := nativeGitOut(ctx, path, nil, nil, append([]string{"rev-parse"}, take...)...)
	if err != nil {
		return "", err
	}
	if len(onOrigin) > 0 {
		remote, err := nativeGitOut(ctx, path, nil, nil, "for-each-ref", "--format=%(objectname)", "refs/remotes/origin")
		if err != nil {
			return "", err
		}
		state += "\n--not\n" + remote
	}
	sum := sha256.Sum256([]byte(strings.Join(take, "\n") + "\n" + state))
	target := filepath.Join(directory, hex.EncodeToString(sum[:8])+".bundle")
	if _, err := os.Stat(target); err == nil {
		return target, nil
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return "", err
	}
	partial := target + ".partial"
	defer os.Remove(partial)
	args := append([]string{"bundle", "create", partial}, take...)
	if _, err := nativeGitOut(ctx, path, nil, nil, append(args, onOrigin...)...); err != nil {
		return "", err
	}
	if err := os.Chmod(partial, 0o600); err != nil {
		return "", err
	}
	return target, os.Rename(partial, target)
}

func dropNativeRefs(ctx context.Context, path, prefix string) error {
	refs, err := nativeGitOut(ctx, path, nil, nil, "for-each-ref", "--format=%(refname)", prefix+"/")
	if err != nil {
		return err
	}
	for _, ref := range strings.Fields(refs) {
		if _, err := nativeGitOut(ctx, path, nil, nil, "update-ref", "-d", ref); err != nil {
			return err
		}
	}
	return nil
}

func nativeBundleDir(runtime nativeRuntime, key, relative string) string {
	return nativeStatePath(runtime, "recovery", key, strings.TrimPrefix(nativeWIPRef(key, relative), nativeWIPRefRoot+"/"+key+"/"))
}

func nativeBundles(directory string) []string {
	found, _ := filepath.Glob(filepath.Join(directory, "*.bundle"))
	return found
}

func latestNativeBundle(directory string) string {
	var latest string
	var newest fs.FileInfo
	for _, path := range nativeBundles(directory) {
		if info, err := os.Stat(path); err == nil && (newest == nil || info.ModTime().After(newest.ModTime())) {
			latest, newest = path, info
		}
	}
	return latest
}

// pruneNativeBundles runs after the record is written, so no record names a removed file.
func pruneNativeBundles(runtime nativeRuntime, record nativeRecovery) {
	for _, tree := range record.Trees {
		if !tree.Clone || tree.Failed != "" {
			continue
		}
		for _, path := range nativeBundles(nativeBundleDir(runtime, record.Key, tree.Relative)) {
			if path != tree.Bundle {
				_ = os.Remove(path)
			}
		}
	}
}

var nativeSCPRemote = regexp.MustCompile(`^[^/]+:`)

// nativeDurableOrigin is origin's URL when it outlives the shadow, without any password
// or token, since the URL is printed to the resumed seat.
func nativeDurableOrigin(ctx context.Context, runtime nativeRuntime, lease nativeLease, path string) string {
	remote, err := nativeGitOut(ctx, path, nil, nil, "remote", "get-url", "origin")
	if err != nil || remote == "" {
		return ""
	}
	local := remote
	if parsed, err := url.Parse(remote); err == nil && strings.Contains(remote, "://") {
		if parsed.Scheme != "file" {
			if parsed.Scheme == "ssh" && parsed.User != nil {
				parsed.User = url.User(parsed.User.Username())
			} else {
				parsed.User = nil
			}
			return parsed.String()
		}
		local = parsed.Path
	} else if nativeSCPRemote.MatchString(remote) {
		return remote
	}
	if !filepath.IsAbs(local) {
		local = filepath.Join(path, local)
	}
	if _, err := os.Stat(local); err != nil || pathInside(lease.SessionRoot, local) || pathInside(runtime.SessionsRoot, local) {
		return ""
	}
	if strings.HasPrefix(remote, "file://") {
		return remote
	}
	return local
}

var shellPlain = regexp.MustCompile(`^[A-Za-z0-9_./:@+=-]+$`)

func shellWord(word string) string {
	if shellPlain.MatchString(word) {
		return word
	}
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}

// describeNativeClone is the restore for a clone: a new checkout beside where it was,
// filled from origin and then from the bundle.
func describeNativeClone(text string, tree nativeRecoveryTree, newProjects string) string {
	target := "<a new directory>"
	if newProjects != "" {
		target = shellWord(filepath.Join(newProjects, tree.Relative) + "-recovered")
	}
	in := "git -C " + target + " "
	first := "git init " + target
	if tree.Origin != "" {
		first = "git clone --no-checkout -- " + shellWord(tree.Origin) + " " + target
	}
	steps := []string{first, in + "fetch --update-head-ok " + shellWord(tree.Bundle) +
		" " + shellWord("+refs/heads/*:refs/heads/*") + " " + shellWord("+refs/aos/*:refs/aos/*")}
	if tree.Branch != "" {
		steps = append(steps, in+"checkout -f -B "+shellWord(tree.Branch)+" "+tree.Head)
	} else {
		steps = append(steps, in+"checkout -f --detach "+tree.Head)
	}
	if tree.Dirty > 0 && tree.Ref != "" {
		steps = append(steps, in+"cherry-pick --no-commit "+shellWord(tree.Ref))
	}
	text += " It was a clone inside the old shadow, saved to a bundle. Restore: " + strings.Join(steps, " && ")
	if len(tree.Branches) > 0 {
		text += fmt.Sprintf(" (the fetch also brings back %d other branch(es) with unpushed commits: %s)",
			len(tree.Branches), strings.Join(tree.Branches, ", "))
	}
	if len(tree.Stashes) > 0 {
		text += fmt.Sprintf(" (%d stash(es), newest at %s, apply with `git stash apply <ref>`)",
			len(tree.Stashes), tree.Stashes[0])
	}
	return text
}

// skippedNote names the untracked files a snapshot left out.
func skippedNote(tree nativeRecoveryTree) string {
	if len(tree.Skipped) == 0 {
		return ""
	}
	named := tree.Skipped[:min(len(tree.Skipped), nativeRecoveryNamed)]
	return fmt.Sprintf(" (%d untracked file(s) too large to save: %s)", len(tree.Skipped), strings.Join(named, ", "))
}

func removeNativeBundles(runtime nativeRuntime, key string) {
	if key == "" || slices.Contains([]string{".", ".."}, key) || strings.ContainsRune(key, filepath.Separator) {
		return
	}
	_ = os.RemoveAll(nativeStatePath(runtime, "recovery", key))
}
