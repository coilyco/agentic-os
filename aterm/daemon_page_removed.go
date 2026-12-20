package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// A removed hosted page leaves an empty file named for its id, so an old link can
// say it was removed (COI-5636). See references/page-store.md.

const (
	// meshPageRemove asks a peer to drop a page it hosts.
	meshPageRemove = "mesh_page_remove"
	removedDirName = "removed"
)

func (d *daemon) removedFile(id string) string {
	return filepath.Join(d.artifactDir, removedDirName, id)
}

func (d *daemon) noteRemoved(id string) {
	if d.artifactDir == "" {
		return
	}
	err := os.MkdirAll(filepath.Dir(d.removedFile(id)), 0o700)
	if err == nil {
		err = os.WriteFile(d.removedFile(id), nil, 0o600)
	}
	if err != nil {
		d.logf("could not keep that page %s was removed: %v", id, err)
	}
}

func (d *daemon) wasRemoved(id string) bool {
	if d.artifactDir == "" || !pageIDPattern.MatchString(id) {
		return false
	}
	_, err := os.Stat(d.removedFile(id))
	return err == nil
}

// pageRemove drops the page wherever it is kept: here, on the pages host, then on a
// linked host. `page@host` names the linked host.
func (d *daemon) pageRemove(cl *client, s *ptySession, message frame) error {
	id, host, addressed := strings.Cut(message.PageID, "@")
	if addressed && host == "" {
		return withExit(exitUsage, fmt.Errorf("%q should read page@host", message.PageID))
	}
	removed := func() error { return cl.c.write(frame{Type: "page_removed", ID: message.ID, PageID: id}) }
	if addressed && !d.isSelfHost(host) {
		d.removeOnPeer(cl, s, message.ID, id, host, nil)
		return nil
	}
	if held, err := d.removeHosted(s, id); err != nil {
		return err
	} else if held {
		return removed()
	}
	var missing error
	if d.pages == nil {
		missing = withReason(reasonNoPages, errors.New("this daemon has no Treehouse pages host. Start it with --treehouse-pages"))
	} else {
		if !pageIDPattern.MatchString(id) {
			return withExit(exitUsage, errors.New("a page id is pg_ and 20 lowercase base32 characters"))
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := d.pages.remove(ctx, id)
		if err == nil {
			d.forgetPublished(id)
			d.forgetViews(id)
			return removed()
		}
		if !errors.Is(err, errPageMissing) {
			return err
		}
		missing = err
	}
	if addressed || !hostedPageID.MatchString(id) || d.mesh.hostNames() == "none" {
		return missing
	}
	d.removeOnPeer(cl, s, message.ID, id, "", missing)
	return nil
}

// removeOnPeer asks host, or every linked host when it is empty, off the client's
// read loop since a peer may take the whole call limit.
func (d *daemon) removeOnPeer(cl *client, s *ptySession, request, id, host string, missing error) {
	ask := frame{Type: meshPageRemove, PageID: id, Role: s.role, Identity: s.identity}
	go func() {
		defer d.guard("page remove")
		if _, err := d.askPageHost(ask, host, missing); err != nil {
			_ = cl.c.write(frame{Type: "error", ID: request, Error: err.Error(), Code: exitCodeFor(err), Reason: reasonFor(err)})
			return
		}
		_ = cl.c.write(frame{Type: "page_removed", ID: request, PageID: id})
	}()
}

// meshRemovePage drops a page this daemon hosts for a peer's seat, which never hosted
// it, so only once the hosting seat has ended.
func (d *daemon) meshRemovePage(link *meshLink, message frame) frame {
	refuse := func(err error) frame {
		return frame{Error: err.Error(), Code: exitCodeFor(err), Reason: reasonFor(err)}
	}
	if !safeRoleSlug(message.Role) || !safeIdentity(message.Identity) || !hostedPageID.MatchString(message.PageID) {
		return refuse(withExit(exitUsage, errors.New("that page removal names no usable role, identity and page")))
	}
	held, err := d.removeHosted(&ptySession{}, message.PageID)
	if !held {
		return refuse(withReason(reasonNoArtifact, fmt.Errorf("no hosted page %q", message.PageID)))
	}
	if err != nil {
		d.logf("refused %s %s@%s the removal of %s", message.Role, message.Identity, link.host, message.PageID)
		return refuse(err)
	}
	d.logf("%s %s@%s removed page %s", message.Role, message.Identity, link.host, message.PageID)
	return frame{PageID: message.PageID}
}
