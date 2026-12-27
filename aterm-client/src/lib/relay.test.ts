import { describe, expect, it } from "vitest";
import { toAsk } from "./daemon-host";
import { askerLine, pointerSeatOf } from "./relay";
import type { Ask } from "./protocol";

const ask = (over: Partial<Ask> = {}): Ask => ({ id: "a1", session: "worker", header: "", question: "Which?", options: [], allowOther: false, multi: false, ...over });
const live = new Set(["worker", "director"]);

describe("toAsk", () => {
  const view = { id: "a1", session: "worker", question: "Which?", options: [{ label: "One" }] };

  it("carries the relay and the director seat that points at it", () => {
    expect(toAsk({ ...view, relay: true, card_seat: "director" })).toMatchObject({ relay: true, cardSeat: "director" });
  });

  it("leaves both off an ask_choice, and off a relay with no director up", () => {
    expect(toAsk(view)).not.toHaveProperty("cardSeat");
    expect(toAsk({ ...view, relay: true, card_seat: "" })).not.toHaveProperty("cardSeat");
  });
});

describe("pointerSeatOf", () => {
  it("is nowhere for a plain ask", () => {
    expect(pointerSeatOf(ask(), live)).toBeNull();
  });

  it("is the director a relayed ask was sent to", () => {
    expect(pointerSeatOf(ask({ relay: true, cardSeat: "director" }), live)).toBe("director");
  });

  it("is nowhere when that director, or the asker, is not on the roster", () => {
    expect(pointerSeatOf(ask({ relay: true, cardSeat: "gone" }), live)).toBeNull();
    expect(pointerSeatOf(ask({ relay: true, session: "gone", cardSeat: "director" }), live)).toBeNull();
  });
});

describe("askerLine", () => {
  const name = (id: string) => (id === "worker" ? "Frog-Ox" : id === "director" ? "Griffin-Goose" : id);
  const relayed = ask({ relay: true, cardSeat: "director" });

  it("is plain on the seat that asked, relayed or not", () => {
    expect(askerLine([relayed], "worker", live, name)).toBe("asking you");
    expect(askerLine([ask()], "worker", live, name)).toBe("asking you");
  });

  it("says who is asking on the director that points there", () => {
    expect(askerLine([relayed], "director", live, name)).toBe("Frog-Ox asks you");
  });

  it("puts the director's own question ahead of a worker's", () => {
    expect(askerLine([relayed, ask({ id: "a2", session: "director" })], "director", live, name)).toBe("asking you");
  });

  it("is nothing for a seat no ask concerns", () => {
    expect(askerLine([ask()], "director", live, name)).toBeNull();
  });
});
