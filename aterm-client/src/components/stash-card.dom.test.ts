// @vitest-environment jsdom
// COI-5489: the quiet line, and restore and discard on a stashed draft.
import { flushSync, mount, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import StashCard from "./StashCard.svelte";
import { app } from "../lib/app.svelte";
import type { HostConnection, Session, StashedDraft } from "../lib/protocol";

// Importing the app dials a host, and a test must reach none.
vi.hoisted(() => {
  vi.stubGlobal(
    "WebSocket",
    class {
      addEventListener(): void {}
      send(): void {}
      close(): void {}
    },
  );
});

const draft: StashedDraft = { id: "d1", session: "s1", ref: "r1", role: "eng-platform", identity: "Beetle-Ox", by: "auto", text: "first line\nsecond line", typedAt: Date.now() - 90_000_000, stashedAt: Date.now(), seen: false };
let shown: ReturnType<typeof mount> | undefined;

function render(sessions: Session[]) {
  const connection = { restoreDraft: vi.fn(), discardDraft: vi.fn(), seeDraft: vi.fn() };
  app.connection = connection as unknown as HostConnection;
  app.sessions = sessions;
  const target = document.body.appendChild(document.createElement("div"));
  shown = mount(StashCard, { target, props: { unseen: [draft] } });
  const press = (name: string) => {
    const button = [...target.querySelectorAll("button")].find((each) => (each.getAttribute("aria-label") ?? each.textContent?.trim()) === name);
    if (!button) throw new Error(`no ${name} button`);
    button.click();
    flushSync();
  };
  return { connection, target, press };
}

afterEach(() => {
  if (shown) void unmount(shown);
  shown = undefined;
  document.body.innerHTML = "";
  app.connection = null;
  app.sessions = [];
});

describe("the stashed draft card", () => {
  it("is one line until opened, and dismissing it only marks the draft seen", () => {
    const { connection, target, press } = render([]);
    expect(target.textContent).toContain("Stashed your unsent draft for");
    expect(target.textContent).not.toContain("second line");
    press("Dismiss the stashed draft line");
    expect(connection.seeDraft).toHaveBeenCalledWith("d1");
    expect(connection.discardDraft).not.toHaveBeenCalled();
  });

  it("restores into a live seat, and deletes only on a second press", () => {
    const { connection, target, press } = render([{ id: "s1", ref: "r1" } as Session]);
    press("Show");
    expect(target.textContent).toContain("second line");
    press("Restore into input");
    expect(connection.restoreDraft).toHaveBeenCalledWith("d1");
    press("Discard");
    expect(connection.discardDraft).not.toHaveBeenCalled();
    press("Delete for good");
    expect(connection.discardDraft).toHaveBeenCalledWith("d1");
  });

  it("offers no restore once the seat has ended", () => {
    const { target, press } = render([{ id: "s1", ref: "a-later-one" } as Session]);
    press("Show");
    expect(target.textContent).toContain("seat ended");
    expect(target.textContent).not.toContain("Restore into input");
    expect(target.textContent).toContain("Copy");
  });
});
