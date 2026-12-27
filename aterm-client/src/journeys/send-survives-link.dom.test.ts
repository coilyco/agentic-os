// a phone's link drops seconds after Send, over and over (the daemon log shows
// a redial after most sends). A send is delivered or visibly failed with a Retry, and is
// never put quietly back in the box. Backgrounding right after Send cannot strand it.
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { redialTuning } from "../lib/daemon-host.ts";
import { composer, fireEvent, pause, pressSend, screen, SEATS, sentTo, startBed, typeInto, until, within, type Bed } from "./bed.ts";

let bed: Bed;
// These journeys drop the link after nearly every send, so each redial must be the short
// first wait. The backoff itself is covered in daemon-host.test.ts.
beforeEach(() => {
  redialTuning.stableLinkMs = 0;
});
afterEach(async () => {
  redialTuning.stableLinkMs = 30_000;
  await bed.stop();
  vi.useRealTimers();
  delete (window as unknown as { __TAURI__?: object }).__TAURI__;
});

/** The Android app's key, which unlocks on a tap. */
function plugin(): void {
  (window as unknown as { __TAURI__: unknown }).__TAURI__ = {
    core: {
      invoke: async (command: string) => {
        if (!command.startsWith("plugin:devicekey|")) return null;
        if (command.endsWith("status")) return { enrolled: true, key_id: "k1", biometric: "ready" };
        return { key_id: "k1", signature: "SIG" };
      },
    },
  };
}

/** Freezes the page's timers: a backgrounded WebView runs none until it returns. */
const freeze = () => vi.useFakeTimers({ shouldAdvanceTime: false, toFake: ["setTimeout", "clearTimeout"] });
/** Lets frozen timers run a beat at a time, real-time replies landing between. */
async function thaw(ms: number): Promise<void> {
  for (let left = ms; left > 0; left -= 250) {
    await vi.advanceTimersByTimeAsync(250);
    await pause(10);
  }
}
/** Thaws the frozen timers at the pace of the real clock until `done`. The link's
 * 8 s watch and the outbox's 30 s memory count real seconds, so fake time must too. */
async function thawUntil(done: () => unknown, what: string, ms = 40_000): Promise<void> {
  const start = performance.now();
  for (let last = start; performance.now() - start < ms; ) {
    await pause(25);
    const now = performance.now();
    await vi.advanceTimersByTimeAsync(Math.max(1, Math.round(now - last)));
    last = now;
    if (done()) return;
  }
  throw new Error(`still waiting for ${what}`);
}
const slow = <T>(find: () => T | null | undefined | false, what: string) =>
  until(find, what, 25_000).catch((error) => {
    throw new Error(`${error.message} :: frames ${JSON.stringify(bed.mock.typed(imp).map((f) => f.replace(/\x1b\[20[01]~/g, "~")))} heard ${JSON.stringify(bed.mock.heard.slice(-12))} row ${sendingRow()?.dataset.state}`);
  });

function visibility(state: "hidden" | "visible"): void {
  Object.defineProperty(document, "visibilityState", { value: state, configurable: true });
  document.dispatchEvent(new Event("visibilitychange"));
}

const readOnly = () => screen.queryAllByText(/Read only\./)[0];
const unlock = () => screen.queryByRole("button", { name: "Unlock with fingerprint" });
const imp = SEATS.imp.id;
const sendingRow = () => document.querySelector<HTMLElement>('[data-row^="sending-"]');
/** What reached the seat, in order, with the bracketed-paste marks left out. */
const typed = () => sentTo(bed).replaceAll("\x1b[200~", "").replaceAll("\x1b[201~", "");
const submits = () => bed.mock.typed(imp).filter((one) => one.endsWith("\r")).length;

async function toSeat(compose = false, inputId = false): Promise<void> {
  bed = await startBed({ device: "phone", lock: true, transcript: true, compose, inputId });
  bed.mock.setTranscript(imp, [{ id: "r1", kind: "reply", text: "Ready.", complete: true, at: "2026-12-09T18:00:00Z" }]);
  plugin();
  await bed.load();
  fireEvent.click(await bed.host());
  fireEvent.click(await until(() => bed.entry(SEATS.imp), "the seat"));
  await until(readOnly, "the seat's own lock");
  fireEvent.click(await until(unlock, "the Unlock button"));
  await until(() => !readOnly(), "the lock to lift");
}

async function send(words: string): Promise<void> {
  typeInto(composer(), words);
  await pressSend();
  await until(() => typed().includes(words), "the words to reach the seat");
}

it("keeps a send sent when the link redials right after it", async () => {
  await toSeat();
  await send("ship the stripe fix");
  // The phone's link drops and redials. The welcome is locked until the resume lands.
  bed.mock.dropClients();
  await slow(() => bed.mock.resumes.length === 1, "the resume");
  await slow(() => !readOnly(), "the lock to lift again");
  await pause(500);
  expect(composer().value, "the words bounced back into the box").toBe("");
  await slow(() => submits() === 1, "the seat to be told to submit");
  expect(typed().match(/ship the stripe fix/g), "the words reached the seat once").toHaveLength(1);
});

it("a send whose Enter fell due while the app was in the background still submits", async () => {
  await toSeat();
  freeze();
  await send("do the thing");
  expect(submits(), "the Enter waits a beat after the paste").toBe(0);
  // The app goes away before that beat passes. Its timers stop and the OS stalls the
  // link, so the socket still reads open when the app returns and Enter runs into it.
  visibility("hidden");
  bed.mock.silenceClients();
  await pause(200);
  visibility("visible");
  await thaw(1000);
  expect(submits(), "nothing can have arrived on a stalled link yet").toBe(0);
  // Eight seconds of nothing, then the redial and the resume.
  await thawUntil(() => bed.mock.resumes.length === 1 && !readOnly(), "the redial to resume");
  await thawUntil(() => submits() === 1, "the seat to be told to submit");
  expect(submits(), "the message sat in the seat's box, never submitted").toBe(1);
  expect(typed().match(/do the thing/g), "the words reached the seat once").toHaveLength(1);
}, 40_000);

it("a send the link lost says so, with a Retry that sends it once", async () => {
  await toSeat();
  bed.mock.silenceClients();
  typeInto(composer(), "are you there");
  await pressSend();
  await until(() => sendingRow(), "the entry");
  // Nothing comes back for 8 s, so the link is declared lost and redials.
  await slow(() => sendingRow()?.dataset.state === "dropped", "the dropped state");
  await slow(() => bed.mock.resumes.length === 1 && !readOnly(), "the redial to resume");
  expect(composer().value, "the words bounced back into the box").toBe("");
  const retry = await until(() => within(sendingRow()!).queryByRole("button", { name: "Retry" }), "a Retry button");
  fireEvent.click(retry);
  const tail = () => bed.mock.typed(imp).slice(-2);
  await slow(() => tail()[0]?.includes("are you there") && tail()[1] === "\r", "the retry's words, then Enter");
  expect(typed().match(/are you there/g), "the words reached the seat once").toHaveLength(1);
  expect(sendingRow()?.dataset.state, "the entry waits for the transcript again").toBe("pending");
}, 40_000);

/** Whether the seat got `words` once, and an Enter after them before the next message. */
function landed(words: string): boolean {
  const frames = bed.mock.typed(imp);
  const at = frames.findIndex((frame) => frame.includes(words));
  if (at < 0 || frames.filter((frame) => frame.includes(words)).length !== 1) return false;
  const next = frames.findIndex((frame, index) => index > at && frame !== "\r");
  return frames.slice(at + 1, next < 0 ? undefined : next).includes("\r");
}

it("lands 10 sends in a row, 3 of them with the app backgrounded right after Send", async () => {
  await toSeat();
  const backgrounded = new Set([3, 6, 9]);
  const redialed = new Set([2, 5, 8]);
  for (let n = 1; n <= 10; n++) {
    const words = `send number ${String(n).padStart(2, "0")}`;
    if (backgrounded.has(n)) freeze();
    await send(words);
    if (backgrounded.has(n)) {
      // The app leaves before the beat after the paste, and the link stalls under it.
      visibility("hidden");
      bed.mock.silenceClients();
      await pause(100);
      visibility("visible");
      await thawUntil(() => bed.mock.resumes.length > 0 && !readOnly() && landed(words), `send ${n} to land`);
      vi.useRealTimers();
    } else {
      if (redialed.has(n)) bed.mock.dropClients();
      await slow(() => landed(words), `send ${n} to land`);
      await slow(() => !readOnly(), "the lock to be lifted");
    }
    expect(composer().value, `send ${n} came back into the box`).toBe("");
    bed.mock.resumes.length = 0;
  }
  for (let n = 1; n <= 10; n++) expect(landed(`send number ${String(n).padStart(2, "0")}`), `send ${n}`).toBe(true);
}, 120_000);

// a host that lists `compose` takes the send as one frame and says it holds it.
// Not confirmed and Retry follow that receipt. A repeated send id types nothing twice.
const sendIds = () => bed.mock.composeFrames;
const lastRow = () => [...document.querySelectorAll<HTMLElement>('[data-row^="sending-"]')].at(-1);

it("sends as one compose frame, never a paste and a timed Enter", async () => {
  await toSeat(true);
  typeInto(composer(), "ship the stripe fix");
  await pressSend();
  await until(() => bed.mock.composes.length === 1, "the compose frame");
  expect(bed.mock.heard, "the paste and the Enter went as input").not.toContain("input");
  expect(bed.mock.composes[0]).toMatchObject({ session: imp, body: "ship the stripe fix" });
  expect(bed.mock.typed(imp), "the host types it, once, then Enter").toEqual(["ship the stripe fix", "\r"]);
  expect(composer().value).toBe("");
});

it("a send whose receipt the link lost is not confirmed, and its Retry types it once", async () => {
  await toSeat(true);
  // The daemon reads the frame and types it, then the link dies before the receipt.
  bed.mock.withholdReceipts(true);
  typeInto(composer(), "are you there");
  await pressSend();
  await until(() => bed.mock.composes.length === 1, "the daemon to take it");
  await slow(() => sendingRow()?.dataset.state === "dropped", "the not confirmed state");
  expect(sendingRow()?.textContent).toContain("Not confirmed");
  await slow(() => bed.mock.resumes.length === 1 && !readOnly(), "the redial to resume");
  expect(composer().value, "the words bounced back into the box").toBe("");
  bed.mock.withholdReceipts(false);
  fireEvent.click(await until(() => within(sendingRow()!).queryByRole("button", { name: "Retry" }), "a Retry button"));
  await slow(() => sendIds().length === 2 && sendingRow()?.dataset.state === "pending" && !sendingRow()?.textContent?.includes("Not confirmed"), "the receipt for the retry");
  expect(sendIds()[1], "the retry changed the send id").toBe(sendIds()[0]);
  expect(bed.mock.composes, "the daemon took it as new twice").toHaveLength(1);
  expect(bed.mock.typed(imp), "the seat got it once").toEqual(["are you there", "\r"]);
}, 40_000);

// COI-4880: the host may have typed a send from the link that died. Taking the words back
// and sending them unchanged repeats the id, so the seat gets them once.
it("words put back from a not confirmed send go again under the same id and type once", async () => {
  await toSeat(true);
  bed.mock.withholdReceipts(true);
  typeInto(composer(), "are you there");
  await pressSend();
  await until(() => bed.mock.composes.length === 1, "the daemon to take it");
  await slow(() => sendingRow()?.dataset.state === "dropped", "the not confirmed state");
  await slow(() => bed.mock.resumes.length === 1 && !readOnly(), "the redial to resume");
  bed.mock.withholdReceipts(false);
  fireEvent.click(await until(() => within(sendingRow()!).queryByRole("button", { name: "Put it back" }), "a Put it back button"));
  await slow(() => composer().value === "are you there", "the words back in the box");
  await pressSend();
  await slow(() => sendIds().length === 2, "the resend to reach the daemon");
  expect(sendIds()[1], "the resend took a new id").toBe(sendIds()[0]);
  expect(bed.mock.composes, "the daemon took it as new twice").toHaveLength(1);
  expect(bed.mock.typed(imp), "the seat got it once").toEqual(["are you there", "\r"]);
}, 40_000);

// COI-5474: a host with no `compose` takes raw input. The resend after Put it back
// repeats the frames' ids, so the host types nothing twice.
it("words put back from a not confirmed raw send repeat its input ids and type once", async () => {
  await toSeat(false, true);
  bed.mock.silenceClients();
  typeInto(composer(), "are you there");
  await pressSend();
  await until(() => sendingRow(), "the entry");
  await slow(() => sendingRow()?.dataset.state === "dropped", "the not confirmed state");
  await slow(() => bed.mock.resumes.length === 1 && !readOnly(), "the redial to resume");
  fireEvent.click(await until(() => within(sendingRow()!).queryByRole("button", { name: "Put it back" }), "a Put it back button"));
  await slow(() => composer().value === "are you there", "the words back in the box");
  await pressSend();
  await slow(() => submits() >= 1, "the seat to be told to submit");
  await pause(500);
  const ids = bed.mock.inputIds.filter((one): one is string => Boolean(one));
  expect(ids.length, "the frames carried no input ids").toBeGreaterThan(0);
  expect(new Set(ids.map((one) => one.replace(/-\d+$/, ""))).size, "the resend took a new base id").toBe(1);
  expect(typed().match(/are you there/g), "the seat got it once").toHaveLength(1);
  expect(submits(), "the seat was told to submit once").toBe(1);
}, 40_000);

it("words edited after Put it back are a new message under a new id", async () => {
  await toSeat(true);
  bed.mock.withholdReceipts(true);
  typeInto(composer(), "are you there");
  await pressSend();
  await until(() => bed.mock.composes.length === 1, "the daemon to take it");
  await slow(() => sendingRow()?.dataset.state === "dropped", "the not confirmed state");
  await slow(() => bed.mock.resumes.length === 1 && !readOnly(), "the redial to resume");
  bed.mock.withholdReceipts(false);
  fireEvent.click(await until(() => within(sendingRow()!).queryByRole("button", { name: "Put it back" }), "a Put it back button"));
  await slow(() => composer().value === "are you there", "the words back in the box");
  typeInto(composer(), "are you there, friend");
  await pressSend();
  await slow(() => sendIds().length === 2, "the resend to reach the daemon");
  expect(sendIds()[1], "edited words kept the old id").not.toBe(sendIds()[0]);
  expect(bed.mock.composes.map((one) => one.body)).toEqual(["are you there", "are you there, friend"]);
}, 40_000);

// "reconnecting" is held back over a quick redial, so the link reads live.
it("a Retry tapped the moment it can be tapped sends", async () => {
  await toSeat(true);
  bed.mock.withholdReceipts(true);
  typeInto(composer(), "are you there");
  await pressSend();
  await until(() => bed.mock.composes.length === 1, "the daemon to take it");
  let tapped = false;
  const tap = new MutationObserver(() => {
    const retry = sendingRow() && within(sendingRow()!).queryByRole("button", { name: "Retry" });
    if (tapped || !retry || (retry as HTMLButtonElement).disabled) return;
    tapped = true;
    bed.mock.withholdReceipts(false);
    fireEvent.click(retry);
  });
  tap.observe(document.body, { subtree: true, childList: true, attributes: true });
  await slow(() => tapped, "a Retry that can be tapped");
  tap.disconnect();
  await slow(() => sendIds().length === 2, "the tap to reach the daemon");
  expect(sendIds()[1], "the retry changed the send id").toBe(sendIds()[0]);
}, 40_000);

it("a held send says why, and one the host cannot type is retried as a new send", async () => {
  await toSeat(true);
  bed.mock.receiptState("held", "this-seat has an unsent draft");
  typeInto(composer(), "after the card");
  await pressSend();
  await slow(() => sendingRow()?.textContent?.includes("Held. this-seat has an unsent draft."), "the held note with the host's reason");
  expect(bed.mock.typed(imp), "a held send is not typed yet").toEqual([]);
  bed.mock.receiptState("failed");
  typeInto(composer(), "this one fails");
  await pressSend();
  await slow(() => lastRow()?.dataset.state === "failed", "the failed state");
  expect(lastRow()?.textContent).toContain("Not delivered");
  bed.mock.receiptState("queued");
  fireEvent.click(within(lastRow()!).getByRole("button", { name: "Retry" }));
  await slow(() => bed.mock.typed(imp).includes("this one fails"), "the retry to land");
  expect(sendIds()[2], "a failed send is retried under a new id").not.toBe(sendIds()[1]);
  expect(bed.mock.typed(imp)).toEqual(["this one fails", "\r"]);
});

it("lands 10 compose sends in a row, 3 with the link dropped right after Send", async () => {
  await toSeat(true);
  for (let n = 1; n <= 10; n++) {
    const words = `send number ${String(n).padStart(2, "0")}`;
    typeInto(composer(), words);
    await pressSend();
    await slow(() => bed.mock.composes.some((one) => one.body === words), `send ${n} to reach the host`);
    if (n % 3 === 0) {
      bed.mock.dropClients();
      await slow(() => bed.mock.resumes.length > 0 && !readOnly(), "the redial to resume");
      bed.mock.resumes.length = 0;
    }
    expect(composer().value, `send ${n} came back into the box`).toBe("");
  }
  expect(bed.mock.composes.map((one) => one.body)).toHaveLength(10);
  expect(new Set(sendIds()).size, "each send had its own id").toBe(10);
  expect(bed.mock.heard).not.toContain("input");
}, 60_000);
