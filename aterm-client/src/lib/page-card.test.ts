import { describe, expect, it } from "vitest";
import { pageCardFacts, stateOf, type PageCardSources } from "./page-card";
import type { SeatArtifact } from "./protocol";

const PAGE = "pg_na46knbsq4tovobkcia2";
const hosted = (extra: Partial<SeatArtifact> = {}): SeatArtifact => ({ id: PAGE, session: "eng-platform-beetle-ox", title: "Which lane?", origin: "treehouse", url: "", html: "", standing: true, waiting: true, seatEnded: false, ...extra });
const from = (extra: Partial<PageCardSources> = {}): PageCardSources => ({
  artifacts: { [PAGE]: hosted() },
  sessions: [{ id: "eng-platform-beetle-ox", identity: "Beetle-Ox" }],
  published: [],
  hosts: [{ id: "local", label: "this Mac" }, { id: "kserv", label: "kserv", daemonId: "dmn_abcdefghij0123" }],
  attachedHostId: "local",
  ...extra,
});

describe("stateOf", () => {
  it.each([
    [{ waiting: true, seatEnded: false }, "waiting"],
    [{ waiting: false, seatEnded: false, storeRev: 3 }, "answered"],
    [{ waiting: false, seatEnded: false }, "open"],
    [{ waiting: false, seatEnded: true }, "ended"],
    [{ waiting: true, seatEnded: true }, "ended"],
    [{ waiting: true, seatEnded: true, storeRev: 2 }, "answered"],
  ] as const)("%j is %s", (page, state) => {
    expect(stateOf(page)).toBe(state);
  });
});

describe("pageCardFacts", () => {
  it("names the title, the hosting seat, the machine and that it is waiting", () => {
    expect(pageCardFacts(PAGE, null, from())).toEqual({ title: "Which lane?", from: "Beetle-Ox", where: "this Mac", state: "waiting", stateText: "Waiting for your answer" });
  });
  it("says answered with the store's rev once it is no longer waiting", () => {
    const answered = pageCardFacts(PAGE, null, from({ artifacts: { [PAGE]: hosted({ waiting: false, storeRev: 4 }) } }));
    expect([answered.state, answered.stateText]).toEqual(["answered", "Answered, rev 4"]);
  });
  it("falls back to the seat's id when the seat is not listed, and to a title for an untitled page", () => {
    const facts = pageCardFacts(PAGE, null, from({ sessions: [], artifacts: { [PAGE]: hosted({ title: "" }) } }));
    expect([facts.from, facts.title]).toEqual(["eng-platform-beetle-ox", "A page"]);
  });
  it("reads a published page from the account's list", () => {
    const facts = pageCardFacts(PAGE, null, from({ artifacts: {}, published: [{ page: PAGE, title: "Plan", files: 1, bytes: 1, created: "", updated: "" }] }));
    expect([facts.title, facts.from, facts.state]).toEqual(["Plan", "Published page", "open"]);
  });
  it("says it has not been read when this device knows nothing of it, naming a machine it does know", () => {
    expect(pageCardFacts(PAGE, "dmn_abcdefghij0123", from({ artifacts: {} }))).toMatchObject({ title: "A Treehouse page", where: "kserv", state: "unread" });
    expect(pageCardFacts(PAGE, "dmn_zzzzzzzzzzzz", from({ artifacts: {} })).where).toBe("another machine");
    expect(pageCardFacts(PAGE, null, from({ artifacts: {} })).where).toBe("");
  });
  it("never trusts a claude.ai artifact that shares an id", () => {
    expect(pageCardFacts(PAGE, null, from({ artifacts: { [PAGE]: hosted({ origin: "claude.ai" }) } })).state).toBe("unread");
  });
});
