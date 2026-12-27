// Two daemons on one machine say a failed list once, and a locked one offers Unlock.
import { mount, unmount } from "svelte";
import { expect, it, vi } from "vitest";
import RemoteSeats from "./RemoteSeats.svelte";

// Importing the app checks its hosts, which would dial a real daemon.
vi.hoisted(() => {
  window.matchMedia = () => ({ matches: false, addEventListener() {}, removeEventListener() {} }) as never;
  globalThis.WebSocket = class {
    addEventListener() {}
    send() {}
    close() {}
  } as never;
});

const group = (id: string, listing: "failed" | "locked") => ({ host: { id } as never, label: "kserv", machine: "m", listing, sessions: [] });

function shown(listing: "failed" | "locked"): { notes: string[]; buttons: string[] } {
  const view = mount(RemoteSeats, { target: document.body, props: { groups: [group("a", listing), group("b", listing)], onopen: () => {} } });
  const result = { notes: [...document.querySelectorAll(".said")].map((each) => each.textContent ?? ""), buttons: [...document.querySelectorAll("button")].map((each) => each.textContent ?? "") };
  void unmount(view);
  document.body.innerHTML = "";
  return result;
}

it("says a failed list once for the two daemons of one machine", () => {
  expect(shown("failed")).toEqual({ notes: ["Its seats could not be listed. This list asks again on its own."], buttons: [] });
});

it("says a locked machine is locked once, with one Unlock", () => {
  expect(shown("locked")).toEqual({ notes: ["Locked, so its seats are hidden."], buttons: ["Unlock"] });
});
