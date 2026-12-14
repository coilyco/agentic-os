package main

import (
	"net"
	"strings"
	"testing"
)

// dialPage is one dial of a page's host link, as the client's hello names it.
func dialPage(t *testing.T, page string, dial int64) *testClient {
	t.Helper()
	raw, err := net.Dial("unix", daemonSocket())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	c := newConn(drainedConn(raw))
	t.Cleanup(func() { _ = c.Close() })
	if err := c.write(frame{Type: "hello", Format: daemonFormat, Client: page, Seq: dial}); err != nil {
		t.Fatalf("hello: %v", err)
	}
	return &testClient{t: t, c: c}
}

func attachLink(t *testing.T, page string, dial int64, session string) *testClient {
	t.Helper()
	link := dialPage(t, page, dial)
	if _, err := link.c.request(frame{Type: "attach", Session: session}); err != nil {
		t.Fatalf("attach: %v", err)
	}
	return link
}

// types sends keys on a link and reports whether that link still answers afterwards. An
// answer means the daemon read the keys first, since it reads a link's frames in order.
func types(link *testClient, session, keys string) bool {
	_ = link.c.write(frame{Type: "input", Session: session, Data: []byte(keys)})
	_, err := link.c.request(frame{Type: "list"})
	return err == nil
}

// COI-3994: the page gave up on its first dial and redialed, then the network handed the
// daemon what the first one had buffered.
func TestAReplacedLinkTypesNothingHoweverLateItsFramesLand(t *testing.T) {
	testDaemon(t)
	seat := composeSeat(t, "scientist-evie")
	stale := attachLink(t, "page-one-1", 1, "scientist-evie")
	fresh := attachLink(t, "page-one-1", 2, "scientist-evie")
	if types(stale, "scientist-evie", "stalewords") {
		t.Fatal("the replaced link is still being read")
	}
	if !types(fresh, "scientist-evie", "freshfreshfresh!freshfreshfresh!") {
		t.Fatal("the new link should work")
	}
	// od prints a row per 16 bytes, so a stale byte would share the first row.
	seat.untilMatch("fresh keys", func(out string) bool { return strings.Contains(squeezed(out), "freshfresh") })
	if strings.Contains(squeezed(seat.output.String()), "stale") {
		t.Fatalf("the replaced link's keys reached the seat: %q", seat.output.String())
	}
}

func TestALateHelloFromAnOlderDialLeavesTheNewerLinkAlone(t *testing.T) {
	testDaemon(t)
	composeSeat(t, "scientist-evie")
	current := attachLink(t, "page-one-1", 5, "scientist-evie")
	late := dialPage(t, "page-one-1", 4)
	if _, err := late.c.request(frame{Type: "list"}); err == nil {
		t.Fatal("an older dial must be refused")
	}
	if !types(current, "scientist-evie", "x") {
		t.Fatal("the newer link should still work")
	}
}

func TestOtherPagesAndClientsThatNameNoneKeepTheirLinks(t *testing.T) {
	testDaemon(t)
	composeSeat(t, "scientist-evie")
	first := attachLink(t, "page-one-1", 1, "scientist-evie")
	other := attachLink(t, "page-two-2", 2, "scientist-evie")
	unnamed := attachLink(t, "", 0, "scientist-evie")
	attachLink(t, "", 0, "scientist-evie")
	for label, link := range map[string]*testClient{"first": first, "other page": other, "unnamed": unnamed} {
		if !types(link, "scientist-evie", "x") {
			t.Errorf("the %s link was closed", label)
		}
	}
}
