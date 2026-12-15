// COI-5075: a seat waiting on the person keeps a mark on its creature, since no word
// on its card says so. Another machine's row has no journey of its own, so it is here.
import { mount, unmount } from "svelte";
import { expect, it, vi } from "vitest";
import RemoteSeats from "./RemoteSeats.svelte";
import type { Session } from "../lib/protocol";

// Importing the app checks its hosts, which would dial a real daemon.
vi.hoisted(() => {
  window.matchMedia = () => ({ matches: false, addEventListener() {}, removeEventListener() {} }) as never;
  globalThis.WebSocket = class {
    addEventListener() {}
    send() {}
    close() {}
  } as never;
});

const seat = (id: string, extra: Partial<Session> = {}): Session => ({ id, role: "eng-platform", identity: id, seat: "claude", state: "idle", pending: 0, drafting: false, paste: true, degraded: [], ...extra });

it("marks only the seat at a prompt, and keeps its work summary", () => {
  const sessions = [seat("Asks", { screen: "prompt", lastReply: "Waiting on a merge call" }), seat("Calm")];
  const view = mount(RemoteSeats, {
    target: document.body,
    props: { groups: [{ host: { id: "h" } as never, label: "server", machine: "m", listing: "listed", sessions }], onopen: () => {} },
  });
  const [asks, calm] = [...document.querySelectorAll('[role="tab"]')];
  expect(asks!.querySelector(".ask-badge")).not.toBeNull();
  expect(calm!.querySelector(".ask-badge")).toBeNull();
  expect(asks!.querySelector(".summary")!.textContent).toContain("Waiting on a merge call");
  expect(asks!.getAttribute("aria-label")).toContain("waiting on a prompt");
  void unmount(view);
  document.body.innerHTML = "";
});
