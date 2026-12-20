package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// A seat's read of a hosted page's store, on this host or over the mesh. The daemon
// that keeps the page decides who reads it. See references/page-store.md.

const (
	// pageReadFeature is in every welcome: a daemon that keeps no page of its own
	// still reads a linked host's.
	pageReadFeature = "page-read"
	// meshPageStore asks a peer for a page it keeps.
	meshPageStore = "mesh_page_store"
)

// readStore is the answer to role for a page this daemon keeps. here is false when
// it keeps no such page, so the read may belong to another host.
func (d *daemon) readStore(id, role string, since *int64) (answer frame, here bool, err error) {
	if err := d.requireDurable(); err != nil {
		return frame{}, false, err
	}
	d.apps.mu.Lock()
	defer d.apps.mu.Unlock()
	entry, err := d.hostedLocked(id)
	if err != nil {
		return frame{}, false, err
	}
	if !entry.answersReadableBy(role) {
		owner := entry.Role
		if owner == "" {
			owner = "no known"
		}
		return frame{}, true, withReason(reasonArtifactOwned, fmt.Errorf(
			"the %s role may not read this page's answers, only the %s role and %s", role, owner, directorRole))
	}
	store := d.storeLocked(id)
	entries, full := store.read(since)
	answer = frame{Type: "page_store", ArtifactID: id, Rev: store.Rev, Entries: entries, Full: full}
	if entry.Typed != nil {
		answer.PageKind = entry.Typed.Kind
	}
	return answer, true, nil
}

// pageStoreRead serves a page kept here at once, and asks linked hosts for any other.
// `page@host` names the host.
func (d *daemon) pageStoreRead(cl *client, s *ptySession, message frame) error {
	id, host, addressed := strings.Cut(message.PageID, "@")
	if addressed && host == "" {
		return withExit(exitUsage, fmt.Errorf("%q should read page@host", message.PageID))
	}
	local := !addressed || d.isSelfHost(host)
	var missing error
	if local {
		answer, here, err := d.readStore(id, s.role, message.SinceRev)
		if here {
			if err != nil {
				return err
			}
			answer.ID = message.ID
			return cl.c.write(answer)
		}
		if addressed || d.mesh.hostNames() == "none" {
			return err
		}
		missing, host = err, ""
	}
	if !hostedPageID.MatchString(id) {
		return withReason(reasonNoArtifact, fmt.Errorf("%q is not a hosted page id", id))
	}
	ask := frame{Type: meshPageStore, PageID: id, SinceRev: message.SinceRev, Role: s.role, Identity: s.identity}
	// Off the client's read loop, since a peer may take the whole call limit.
	go func() {
		defer d.guard("page read")
		answer, err := d.readRemoteStore(ask, host, missing)
		if err != nil {
			_ = cl.c.write(frame{Type: "error", ID: message.ID, Error: err.Error(), Code: exitCodeFor(err), Reason: reasonFor(err)})
			return
		}
		_ = cl.c.write(frame{Type: "page_store", ID: message.ID, ArtifactID: id, Rev: answer.Rev, Entries: answer.Entries, Full: answer.Full, PageKind: answer.PageKind})
	}()
	return nil
}

// readRemoteStore asks host, or every linked host when it is empty. A page id is
// random, so at most one keeps it. missing is this host's own refusal.
func (d *daemon) readRemoteStore(ask frame, host string, missing error) (frame, error) {
	var links []*meshLink
	if host != "" {
		link := d.linkTo(host)
		if link == nil {
			return frame{}, d.noLink(host)
		}
		links = []*meshLink{link}
	} else {
		links = d.mesh.links()
	}
	answers, failures := make([]frame, len(links)), make([]error, len(links))
	var group sync.WaitGroup
	for index, link := range links {
		group.Add(1)
		go func() {
			defer group.Done()
			answers[index], failures[index] = link.call(ask, meshPace.call)
		}()
	}
	group.Wait()
	var unasked []string
	for index, err := range failures {
		switch {
		case err == nil:
			return answers[index], nil
		case answers[index].Reason == reasonNoArtifact:
		case answers[index].Reason != "":
			// The host that keeps the page turned the read down.
			return frame{}, withReason(answers[index].Reason, err)
		default:
			unasked = append(unasked, err.Error())
		}
	}
	if missing == nil {
		missing = withReason(reasonNoArtifact, fmt.Errorf("no hosted page %q on %s", ask.PageID, host))
	}
	if len(unasked) > 0 {
		slices.Sort(unasked)
		return frame{}, withReason(reasonFor(missing), fmt.Errorf("%w. Not asked: %s", missing, strings.Join(unasked, ", ")))
	}
	return frame{}, missing
}

// meshReadStore answers a peer's read. The role is that daemon's word, as it is for a
// send, and the check is this one's.
func (d *daemon) meshReadStore(link *meshLink, message frame) frame {
	refuse := func(err error) frame {
		return frame{Error: err.Error(), Code: exitCodeFor(err), Reason: reasonFor(err)}
	}
	if !safeRoleSlug(message.Role) || !safeIdentity(message.Identity) || !hostedPageID.MatchString(message.PageID) {
		return refuse(withExit(exitUsage, errors.New("that page read names no usable role, identity and page")))
	}
	answer, here, err := d.readStore(message.PageID, message.Role, message.SinceRev)
	if !here {
		return refuse(withReason(reasonNoArtifact, fmt.Errorf("no hosted page %q", message.PageID)))
	}
	if err != nil {
		d.logf("refused %s %s@%s the store of %s", message.Role, message.Identity, link.host, message.PageID)
		return refuse(err)
	}
	d.logf("%s %s@%s read the store of %s", message.Role, message.Identity, link.host, message.PageID)
	return answer
}
