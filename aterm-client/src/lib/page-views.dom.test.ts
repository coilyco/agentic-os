// @vitest-environment jsdom
// COI-5679: opening a page reports the view, and the list marks unopened pages.
import { afterEach, describe, expect, it, vi } from "vitest";
import { app, openPage, refreshPageViews } from "./app.svelte";
import { listRows } from "./page-list";
import type { HostConnection, PageViewChannel, SeatArtifact } from "./protocol";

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

const HOSTED = "pg_aaaaaaaaaaaaaaaaaaaa";
const artifact = (id: string, origin: SeatArtifact["origin"]): SeatArtifact => ({ id, session: "seat-1", title: id, origin, url: "", html: "", standing: false, waiting: false, seatEnded: false });

function connect(channel: Partial<PageViewChannel>) {
  app.connection = { pageViews: channel } as unknown as HostConnection;
}

afterEach(() => {
  app.connection = null;
  app.artifacts = {};
  app.pageViews = {};
  app.pageOpen = null;
});

describe("opening a page", () => {
  it("tells the daemon about a page it hosts and keeps the count it answers", async () => {
    const opened = vi.fn().mockResolvedValue({ views: 1, lastViewed: "2026-12-27T05:30:00Z" });
    connect({ opened });
    app.artifacts = { [HOSTED]: artifact(HOSTED, "treehouse") };
    openPage(HOSTED);
    expect(opened).toHaveBeenCalledWith(HOSTED);
    await vi.waitFor(() => expect(app.pageViews[HOSTED]).toEqual({ views: 1, lastViewed: "2026-12-27T05:30:00Z" }));
  });

  it("says nothing of a claude.ai page, which no daemon counts", () => {
    const opened = vi.fn();
    connect({ opened });
    app.artifacts = { art: artifact("art", "claude.ai") };
    openPage("art");
    expect(opened).not.toHaveBeenCalled();
  });

  it("still opens when the daemon counts nothing or refuses", async () => {
    app.artifacts = { [HOSTED]: artifact(HOSTED, "treehouse") };
    openPage(HOSTED);
    expect(app.pageOpen).toBe(HOSTED);
    connect({ opened: vi.fn().mockRejectedValue(new Error("no_page")) });
    openPage(HOSTED);
    await Promise.resolve();
    expect(app.pageViews).toEqual({});
  });
});

describe("the list's unopened mark", () => {
  const sessions = [{ id: "seat-1", identity: "Ox" }];

  it("follows the daemon's counts, and a count of one clears it", async () => {
    app.artifacts = { [HOSTED]: artifact(HOSTED, "treehouse") };
    const counts = vi.fn().mockResolvedValueOnce({ [HOSTED]: { views: 0 } }).mockResolvedValueOnce({ [HOSTED]: { views: 1, lastViewed: "2026-12-27T05:30:00Z" } });
    connect({ counts });
    await refreshPageViews();
    expect(listRows(Object.values(app.artifacts), sessions, [], app.pageViews)[0]!.unopened).toBe(true);
    await refreshPageViews();
    expect(listRows(Object.values(app.artifacts), sessions, [], app.pageViews)[0]!.unopened).toBe(false);
  });

  it("keeps the last marks when the daemon cannot answer", async () => {
    app.pageViews = { [HOSTED]: { views: 0 } };
    connect({ counts: vi.fn().mockRejectedValue(new Error("offline")) });
    await refreshPageViews();
    expect(app.pageViews).toEqual({ [HOSTED]: { views: 0 } });
  });
});
