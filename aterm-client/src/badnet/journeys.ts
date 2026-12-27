// The journeys the bad-network lane runs: the real app in jsdom, dialling a real daemon
// through the bad link, and what a person would feel recorded for each one.
import { randomUUID } from "node:crypto";
import { composer, fireEvent, openCard, pause, pressSend, screen, screenText, typeInto, until, within, type Bed, type Seat } from "../journeys/bed.ts";
import { type Link } from "./link.ts";
import { alpha, beta, cards, load1m, type Rig, type SeatSpec } from "./rig.ts";

export type LaneBed = Omit<Bed, "mock" | "another">;

/** One journey under one condition. */
export interface Row {
  condition: string;
  journey: string;
  ok: boolean;
  seconds: number | null;
  detail: Record<string, unknown>;
}

export interface Ctx {
  bed: LaneBed;
  rig: Rig;
  link: Link;
  condition: string;
  /** How long a journey waits for its screen, in ms. */
  budgetMs: number;
  rows: Row[];
  /** Each time a sent message's entry read as not taken, from the watcher. */
  states: string[];
}

// The bed types its seats as the mock roster's, which a throwaway daemon's are not.
const seatOf = (spec: SeatSpec) => ({ id: spec.session, name: spec.identity }) as unknown as Seat;
const ALPHA = seatOf(alpha);
const BETA = seatOf(beta);
const CARDS = seatOf(cards);

// What the page says while the link is broken, and a send the host never took.
const BROKEN = /reconnecting|stopped answering|not answering|is unreachable/i;
const FALSE_UNSENT = "Not in the transcript yet";

const now = (): number => performance.now();
const secs = (since: number): number => Math.round(((now() - since) / 1000) * 100) / 100;

/** Polls until `check` holds and returns the seconds it took, or null if it never did. */
async function waitFor(check: () => boolean, ms: number): Promise<number | null> {
  const start = now();
  while (now() - start < ms) {
    try {
      if (check()) return (now() - start) / 1000;
    } catch {
      // A page mid-change throws, and the next poll asks again.
    }
    await pause(100);
  }
  return null;
}

const transcript = (): Element | null => document.querySelector(".transcript");
const bodyWithoutTranscript = (): string => (document.body.textContent ?? "").replace(transcript()?.textContent ?? "", "");

/** The page reads as connected: no reconnect words outside the transcript, and a composer
 * that takes input. */
function connected(): boolean {
  const field = document.querySelector<HTMLTextAreaElement>("#composer-input");
  return !BROKEN.test(bodyWithoutTranscript()) && !!field && !field.disabled && !field.readOnly;
}
/** The transcript's own stale badge. */
const fresh = (): boolean => !document.querySelector('.transcript[data-phase="stale"]');
const usable = (): boolean => connected() && fresh();

function record(ctx: Ctx, journey: string, ok: boolean, seconds: number | null, before: { down: number; up: number; connections: number }, detail: Record<string, unknown> = {}): Row {
  const after = ctx.link.snapshot();
  const row: Row = {
    condition: ctx.condition,
    journey,
    ok,
    seconds: seconds === null ? null : Math.round(seconds * 100) / 100,
    detail: { ...detail, link_down_bytes: after.down - before.down, link_up_bytes: after.up - before.up, link_connections: after.connections - before.connections },
  };
  ctx.rows.push(row);
  const shown = Object.entries(row.detail).filter(([key]) => !key.startsWith("link_") && key !== "timeline");
  console.log(`  ${ctx.condition.padEnd(13)} ${journey.padEnd(22)} ${ok ? "ok " : "BAD"} ${row.seconds}s ${JSON.stringify(Object.fromEntries(shown))}`);
  return row;
}
const mark = (ctx: Ctx) => {
  const { down, up, connections } = ctx.link.snapshot();
  return { down, up, connections };
};

/** Counts every moment a sent message reads as not taken, however briefly. */
export function watchFalseUnsent(ctx: Ctx): () => void {
  const seen = new Set<Element>();
  const observer = new MutationObserver(() => {
    for (const row of document.querySelectorAll<HTMLElement>('[data-row^="sending-"]')) {
      const state = row.dataset.state ?? "";
      const key = `${row.dataset.row}:${state}`;
      if (state === "pending" || row.dataset.badnetSeen?.includes(key)) continue;
      row.dataset.badnetSeen = `${row.dataset.badnetSeen ?? ""}${key};`;
      seen.add(row);
      ctx.states.push(state);
    }
  });
  observer.observe(document.body, { subtree: true, childList: true, attributes: true, attributeFilter: ["data-state"] });
  return () => observer.disconnect();
}

/** A cold page load to the seat's terminal on screen and the composer usable. */
export async function openSeat(ctx: Ctx): Promise<boolean> {
  const before = mark(ctx);
  const t0 = now();
  try {
    await ctx.bed.openSeat(ALPHA);
    const text = await waitFor(() => screenText().includes("Alpha seat"), ctx.budgetMs);
    const ready = await waitFor(usable, ctx.budgetMs);
    return record(ctx, "open-seat", text !== null && ready !== null, secs(t0), before, { seat_text: text !== null, usable: ready !== null, load_1m: load1m() }).ok;
  } catch (error) {
    return record(ctx, "open-seat", false, null, before, { why: String(error).split("\n")[0] }).ok;
  }
}

/** The seat's transcript showing its seeded reply. */
export async function readTranscript(ctx: Ctx): Promise<void> {
  const before = mark(ctx);
  const t0 = now();
  try {
    await ctx.bed.pickView("Focus");
    const took = await waitFor(() => !!transcript()?.textContent?.includes("Seeded reply from Alpha."), ctx.budgetMs);
    record(ctx, "read-transcript", took !== null, took === null ? null : secs(t0), before);
  } catch (error) {
    record(ctx, "read-transcript", false, null, before, { why: String(error).split("\n")[0] });
  }
}

/** Sends from the composer and follows the message to the seat and back. */
export async function sendText(ctx: Ctx, words: string): Promise<void> {
  const received = () => ctx.rig.received(alpha);
  const taken0 = received().length;
  const states0 = ctx.states.length;
  const before = mark(ctx);
  const t0 = now();
  try {
    typeInto(composer(), words);
    await pressSend();
  } catch (error) {
    record(ctx, "send-text", false, null, before, { why: String(error).split("\n")[0] });
    return;
  }
  const window = Math.max(45_000, ctx.budgetMs);
  const got = await waitFor(() => received().slice(taken0).some((line) => line.text.includes(words)), window);
  const settle = () => document.querySelectorAll('[data-row^="sending-"]').length === 0;
  let settled = got === null ? null : await waitFor(settle, Math.max(1000, window - got * 1000) + 2000);
  // Past the client's 30 s mark, so a late settle still shows what it said.
  if (got !== null && settled === null) settled = await waitFor(settle, 35_000);
  const taken = received().slice(taken0).filter((line) => line.text.includes(words));
  const shown = document.body.textContent ?? "";
  const false_states = ctx.states.slice(states0);
  record(ctx, "send-text", got !== null && taken.length === 1 && !false_states.includes("unsent") && !shown.includes(FALSE_UNSENT), got, before, {
    seat_received: taken.length,
    duplicated: taken.length > 1,
    lost: got === null,
    settled_seconds: settled === null || got === null ? null : Math.round((got + settled) * 100) / 100,
    false_states,
    unsent_now: shown.includes(FALSE_UNSENT),
    not_sent_notice: shown.includes("Not sent"),
    draft_kept: composer()?.value.includes(words) ?? false,
  });
  void t0;
}

/** A daemon card on screen, then the pick in the seat's log. */
export async function answerCard(ctx: Ctx): Promise<void> {
  const before = mark(ctx);
  const t0 = now();
  const picks0 = ctx.rig.picks().length;
  try {
    await ctx.bed.switchSeat(CARDS);
    const open = await openCard();
    const shownAt = secs(t0);
    const green = await until(() => within(open).queryByRole("button", { name: /green/ }), "the green choice", ctx.budgetMs);
    const clicked = now();
    fireEvent.click(green);
    const got = await waitFor(() => ctx.rig.picks().length > picks0, Math.max(45_000, ctx.budgetMs));
    const picks = ctx.rig.picks().slice(picks0);
    record(ctx, "answer-card", got !== null && picks.filter((pick) => pick === "green").length === 1, got, before, {
      card_shown_seconds: shownAt,
      picks,
      lost: got === null,
      duplicated: picks.filter((pick) => pick === "green").length > 1,
      since_click: secs(clicked),
    });
  } catch (error) {
    record(ctx, "answer-card", false, null, before, { why: String(error).split("\n")[0] });
  }
}

/** The other seat's own words on screen, and back. */
export async function pageSeats(ctx: Ctx): Promise<void> {
  for (const seat of [BETA, ALPHA]) {
    const before = mark(ctx);
    const t0 = now();
    const journey = `page-to-${seat.name.toLowerCase()}`;
    try {
      await ctx.bed.switchSeat(seat);
      const took = await waitFor(() => screenText().includes(`${seat.name} seat`) || !!transcript()?.textContent?.includes(`Seeded reply from ${seat.name}.`), ctx.budgetMs);
      record(ctx, journey, took !== null, took === null ? null : secs(t0), before);
    } catch (error) {
      record(ctx, journey, false, null, before, { why: String(error).split("\n")[0] });
    }
  }
}

/** The link goes, a message is tried, the link comes back, and nothing is touched. */
export async function dropAndRecover(ctx: Ctx, kind: string, seconds: number, capMs: number): Promise<void> {
  const before = mark(ctx);
  const dropped = now();
  if (kind.startsWith("switch")) ctx.link.switch(kind === "switch-reset");
  else ctx.link.drop();
  await pause(2000);
  const words = `typed during the drop ${randomUUID().slice(0, 6)}`;
  const taken0 = ctx.rig.received(alpha).length;
  const states0 = ctx.states.length;
  // A Send that never enables is an answer too, so say whether it was pressed.
  let clicked = false;
  try {
    typeInto(composer(), words);
    for (let wait = 0; wait < 30 && !clicked; wait++) {
      await pause(100);
      const send = document.querySelector<HTMLButtonElement>("form.composer button.primary:enabled");
      if (send) fireEvent.click(send);
      clicked = Boolean(send);
    }
  } catch {
    // The page refused it, which the notice below records.
  }
  await pause(1000);
  let during = document.body.textContent ?? "";
  // A switch has no end: the old path is gone at once, a new one up in seconds.
  const until_ = dropped + (seconds ? seconds * 1000 : 40_000);
  const noticed = await waitFor(() => !usable(), Math.max(0, until_ - now()));
  const noticedAfter = noticed === null ? null : Math.round(((now() - dropped) / 1000) * 100) / 100;
  await pause(Math.max(0, until_ - now()));
  during += document.body.textContent ?? "";
  if (!kind.startsWith("switch")) ctx.link.restore();
  const up = now();
  const back = await waitFor(usable, capMs);
  let reloaded: number | null = null;
  const stuck = back === null ? (document.body.textContent ?? "").split("\n").map((line) => line.trim()).filter(Boolean).slice(-12) : null;
  if (back === null) {
    const t = now();
    await ctx.bed.reload();
    await ctx.bed.reopenSeat(ALPHA);
    reloaded = await waitFor(usable, 60_000);
    if (reloaded !== null) reloaded = secs(t);
  }
  // Held bytes land at the sender's next retransmit, seconds after the link is back.
  const looked = (now() - up) / 1000;
  const arrived = await waitFor(() => ctx.rig.received(alpha).slice(taken0).some((line) => line.text.includes(words)), 45_000);
  const taken = ctx.rig.received(alpha).slice(taken0).filter((line) => line.text.includes(words));
  const draft = composer()?.value ?? "";
  // The client's notice can come after the link is back, so read the end state too.
  during += document.body.textContent ?? "";
  const false_states = ctx.states.slice(states0);
  const lost = taken.length === 0 && !draft.includes(words) && !during.includes("Not sent") && !during.includes("Not confirmed");
  record(ctx, `recover-${kind}`, back !== null && !lost, back, before, {
    outage_seconds: seconds,
    broken_shown_after: noticedAfter,
    needs_hand_reload: back === null,
    usable_after_reload: reloaded,
    stuck_screen: stuck,
    false_states,
    send_during_drop: {
      send_pressed: clicked,
      seat_received: taken.length,
      arrived_after_back: arrived === null ? null : Math.round((looked + arrived) * 10) / 10,
      not_sent_notice: during.includes("Not sent") || during.includes("Not confirmed"),
      draft_kept: draft.includes(words),
      silently_lost: lost,
    },
    connected_now: connected(),
    transcript_stale_now: back === null ? !fresh() : false,
  });
}

/** After a drop, the transcript reads fresh again with the seat's reply, untouched. */
export async function recoverTranscript(ctx: Ctx): Promise<void> {
  const before = mark(ctx);
  const t0 = now();
  const took = await waitFor(() => fresh() && !!transcript()?.textContent?.includes("Seeded reply from Alpha."), ctx.budgetMs);
  record(ctx, "recover-transcript", took !== null, took === null ? null : secs(t0), before);
}
