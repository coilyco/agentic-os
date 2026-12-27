// the one list of pages, and when a row is put away.
import { describe, expect, it } from "vitest";
import { agoText, listRows, whyHidden, type ListRow, type PageMemory } from "./page-list";
import type { SeatArtifact } from "./protocol";

const HOUR = 3_600_000;
const NOW = Date.parse("2026-01-10T12:00:00Z");

const artifact = (id: string, extra: Partial<SeatArtifact> = {}): SeatArtifact => ({ id, session: "seat-1", title: id, origin: "claude.ai", url: "", html: "", standing: false, waiting: false, seatEnded: false, ...extra });
const published = (page: string, updated: string) => ({ page, title: page, files: 1, bytes: 1, created: updated, updated });
const row = (extra: Partial<ListRow> = {}): ListRow => ({ id: "p", source: "seat", title: "p", from: "from Ox", at: null, changed: null, endedAt: null, waiting: false, held: false, seatEnded: false, unopened: false, ...extra });
const memory = (extra: Partial<PageMemory> = {}): PageMemory => ({ dismissed: {}, endedSeen: {}, keepEndedHours: 24, ...extra });

it("lists waiting pages, then live seats', then published newest first, then ended seats'", () => {
  const rows = listRows(
    [artifact("gone", { seatEnded: true }), artifact("live"), artifact("asks", { waiting: true })],
    [{ id: "seat-1", identity: "Ox" }],
    [published("pg_old", "2026-01-08T00:00:00Z"), published("pg_new", "2026-01-09T00:00:00Z")],
  );
  expect(rows.map((each) => each.id)).toEqual(["asks", "live", "pg_new", "pg_old", "gone"]);
  expect(rows.map((each) => each.from)).toEqual(["from Ox", "from Ox", "published page", "published page", "from Ox, seat ended"]);
});

describe("an unopened page", () => {
  const rows = listRows([artifact("hosted"), artifact("seen"), artifact("elsewhere")], [{ id: "seat-1", identity: "Ox" }], [published("pg_new", "2026-01-09T00:00:00Z")], {
    hosted: { views: 0 },
    seen: { views: 2, lastViewed: "2026-01-10T11:00:00Z" },
    pg_new: { views: 0 },
  });
  const unopened = (id: string) => rows.find((each) => each.id === id)?.unopened;

  it("is a page its daemon counts and nobody has opened", () => {
    expect(unopened("hosted")).toBe(true);
    expect(unopened("pg_new")).toBe(true);
  });
  it("is not a page opened, or one the daemon does not count", () => {
    expect(unopened("seen")).toBe(false);
    expect(unopened("elsewhere")).toBe(false);
  });
});

describe("a dismissed page", () => {
  const put = memory({ dismissed: { p: { at: NOW, waiting: false } } });

  it("is put away", () => expect(whyHidden(row(), put, NOW)).toBe("dismissed"));
  it("comes back when it is published again", () => expect(whyHidden(row({ at: NOW + 1, changed: NOW + 1 }), put, NOW)).toBeNull());
  it("comes back when it starts waiting", () => expect(whyHidden(row({ waiting: true }), put, NOW)).toBeNull());
  it("stays away when it was already waiting as it was dismissed", () => {
    expect(whyHidden(row({ waiting: true }), memory({ dismissed: { p: { at: NOW, waiting: true } } }), NOW)).toBe("dismissed");
  });
});

describe("an ended seat's page", () => {
  const ended = row({ seatEnded: true });
  const seen = (hoursAgo: number, keepEndedHours = 24) => memory({ endedSeen: { p: NOW - hoursAgo * HOUR }, keepEndedHours });

  it("stays for the set time, then drops", () => {
    expect(whyHidden(ended, seen(23), NOW)).toBeNull();
    expect(whyHidden(ended, seen(24), NOW)).toBe("ended");
    expect(whyHidden(ended, seen(2, 1), NOW)).toBe("ended");
  });
  it("stays while it is marked as waiting", () => expect(whyHidden(row({ seatEnded: true, held: true }), seen(48), NOW)).toBeNull());
  it("stays when the setting is Always", () => expect(whyHidden(ended, seen(999, 0), NOW)).toBeNull());
});

it("words an age", () => {
  expect(agoText(NOW - 2_000, NOW)).toBe("just now");
  expect(agoText(NOW - 12 * 60_000, NOW)).toBe("12m ago");
  expect(agoText(NOW - 49 * HOUR, NOW)).toBe("2d ago");
});
