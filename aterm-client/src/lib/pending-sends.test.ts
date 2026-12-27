import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cancelPending, landedFor, markDropped, markLost, noteReceipt, notePending, retrySend, reuseSendId, pendingFor, putBack, readPast, sameWords, settlePending, shownText, SKEW_MS, takeBack, UNSENT_AFTER_MS, waitingSince } from "./pending-sends.svelte";
import { decodeItem, type TranscriptItem, unwrapPasted } from "./transcript";

const prompt = (id: string, text: string, at?: number): TranscriptItem => ({ id, kind: "prompt", text, ...(at === undefined ? {} : { at }) });

describe("pending sends", () => {
  it("says when a send that waited landed, and nothing for one taken at once", () => {
    const sentAt = Date.now() - 4 * 60_000;
    notePending("late", "the about page", sentAt);
    notePending("late", "and the photo");
    settlePending("late", [prompt("p1", "the about page", sentAt + 3 * 60_000), prompt("p2", "and the photo")], true);
    expect(landedFor("late", "p1")).toEqual({ at: sentAt + 3 * 60_000, waited: 3 * 60_000 });
    expect(landedFor("late", "p2")).toBeUndefined();
  });

  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("shows at once and resolves to the one real entry, leaving none beside it", () => {
    notePending("a", "run the gate", Date.now());
    expect(pendingFor("a").map((one) => one.state)).toEqual(["pending"]);
    expect(settlePending("a", [prompt("p1", "run the gate")], true)).toBe(1);
    expect(pendingFor("a")).toHaveLength(0);
  });

  it("keeps an entry for words that are not in the transcript, and calls it unsent after the timeout", () => {
    notePending("b", "still here");
    settlePending("b", [prompt("p1", "something else")], true);
    expect(pendingFor("b")[0]?.state).toBe("pending");
    vi.advanceTimersByTime(UNSENT_AFTER_MS - 1);
    expect(pendingFor("b")[0]?.state).toBe("pending");
    vi.advanceTimersByTime(1);
    expect(pendingFor("b")[0]?.state).toBe("unsent");
  });

  it("resolves an unsent entry when the prompt arrives late", () => {
    notePending("c", "late one");
    vi.advanceTimersByTime(UNSENT_AFTER_MS + 1000);
    expect(settlePending("c", [prompt("p9", "late one")], true)).toBe(1);
    expect(pendingFor("c")).toHaveLength(0);
  });

  it("marks sends at a dropped link at once, keeps them through the timeout, and settles a late arrival", () => {
    const earlier = Date.now() - 5 * 60_000;
    notePending("drop", "before the drop", earlier);
    notePending("drop", "into the drop");
    markDropped("drop", Date.now());
    expect(pendingFor("drop").map((one) => one.state)).toEqual(["pending", "dropped"]);
    vi.advanceTimersByTime(UNSENT_AFTER_MS + 1000);
    expect(pendingFor("drop")[1]?.state).toBe("dropped");
    expect(settlePending("drop", [prompt("p1", "into the drop")], true)).toBe(1);
    expect(pendingFor("drop").map((one) => one.text)).toEqual(["before the drop"]);
  });

  it("hands a dropped send's words to the composer once, and takes the entry away", () => {
    const id = notePending("back", "say it again");
    markDropped("back", Date.now());
    putBack(id);
    expect(pendingFor("back")).toHaveLength(0);
    expect(takeBack("back")).toBe("say it again");
    expect(takeBack("back")).toBeUndefined();
  });

  it("hands a put-back compose send's id to an unchanged resend, once (COI-4880)", () => {
    const id = notePending("reuse", "say it again", Date.now(), 0, [], "s-lost-id-0001");
    markLost("reuse", "s-lost-id-0001");
    putBack(id);
    expect(reuseSendId("reuse", "say it again  ", [])).toBe("s-lost-id-0001");
    expect(reuseSendId("reuse", "say it again", [])).toBeUndefined();
  });

  it("gives edited words, a file, another seat, or a host-failed send a new id (COI-4880)", () => {
    const edited = notePending("edit", "say it again", Date.now(), 0, [], "s-lost-id-0002");
    markLost("edit", "s-lost-id-0002");
    putBack(edited);
    expect(reuseSendId("edit", "say it differently", [])).toBeUndefined();
    expect(reuseSendId("edit", "say it again", ["/up/a.png"])).toBeUndefined();
    expect(reuseSendId("elsewhere", "say it again", [])).toBeUndefined();
    const failed = notePending("failed", "not typed", Date.now(), 0, [], "s-fail-id-0003");
    noteReceipt("failed", "s-fail-id-0003", { state: "failed" });
    putBack(failed);
    expect(reuseSendId("failed", "not typed", [])).toBeUndefined();
  });

  it("lets one prompt resolve one send, so two sends of the same words stay two", () => {
    notePending("d", "yes");
    notePending("d", "yes");
    expect(settlePending("d", [prompt("p1", "yes")], true)).toBe(1);
    expect(pendingFor("d")).toHaveLength(1);
    // The same prompt seen again does not resolve the second.
    expect(settlePending("d", [prompt("p1", "yes")], true)).toBe(0);
    expect(settlePending("d", [prompt("p2", "yes")], true)).toBe(1);
  });

  it("trusts a first read's prompt only by its stamp, so an old identical prompt is not this send", () => {
    const sentAt = Date.now();
    notePending("e", "ok", sentAt);
    expect(settlePending("e", [prompt("old", "ok", sentAt - SKEW_MS - 1)], false)).toBe(0);
    expect(settlePending("e", [prompt("noat", "ok")], false)).toBe(0);
    expect(settlePending("e", [prompt("new", "ok", sentAt - 1000)], false)).toBe(1);
  });

  it("is per seat", () => {
    notePending("f", "here");
    expect(settlePending("g", [prompt("p1", "here")], true)).toBe(0);
    expect(pendingFor("f")).toHaveLength(1);
  });

  it("cancels a refused send, and its timer goes with it", () => {
    const id = notePending("h", "refused");
    cancelPending(id);
    expect(pendingFor("h")).toHaveLength(0);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("reads an image's path before the words as the same words, and a folded line break too", () => {
    expect(sameWords("what is this", "[Attached image: /tmp/aterm/images/x.png] what is this")).toBe(true);
    expect(sameWords("line one\nline two", "line one line two")).toBe(true);
    expect(sameWords("what", "what is this")).toBe(false);
    expect(sameWords("", "anything")).toBe(false);
  });

  it("names a send of only pictures, and settles it on an image marker and nothing else", () => {
    const at = Date.now();
    notePending("i", "", at, 2);
    expect(shownText(pendingFor("i")[0]!)).toBe("2 images sent");
    expect(shownText({ text: "", images: 1 })).toBe("An image sent");
    expect(settlePending("i", [prompt("p1", "some other words")], true)).toBe(0);
    expect(settlePending("i", [prompt("p2", "[Image #1] [Image #2]")], true)).toBe(1);
    expect(pendingFor("i")).toHaveLength(0);
  });

  // the shape a real claude transcript holds for a picture sent with no words.
  it("settles a send of only a picture on claude's marker and attached path", () => {
    const path = "/tmp/aterm-1/images/seat-1/cc8ace906ec2d558c4068e1b.png";
    notePending("claude-only", "", Date.now(), 1, [path]);
    expect(settlePending("claude-only", [prompt("p1", `[Image #6][Attached image: ${path}]`)], true)).toBe(1);
    notePending("claude-other", "", Date.now(), 1, ["/tmp/aterm-1/images/seat-1/aaaa.png"]);
    expect(settlePending("claude-other", [prompt("p2", "[Image #2][Attached image: /tmp/aterm-1/images/seat-1/bbbb.png] some words")], true)).toBe(0);
  });

  it("settles a send of words and a picture on its path, even when the harness changed the words", () => {
    const path = "/tmp/aterm-1/images/seat-1/upload-3.png";
    notePending("claude-both", "what is this", Date.now(), 1, [path]);
    expect(settlePending("claude-both", [prompt("p1", `[Image #1][Attached image: ${path}] what is this`)], true)).toBe(1);
    notePending("claude-bent", "what   is\nthis?", Date.now(), 1, [path]);
    expect(settlePending("claude-bent", [prompt("p2", `[Image #2][Attached image: ${path}] what is this`)], true)).toBe(1);
  });

  // Claude Code records a "!" line as its command inside shell-mode tags.
  it("settles a ! line on the command claude records inside its shell-mode tags", () => {
    notePending("bang", "! gcloud projects list", Date.now());
    expect(settlePending("bang", [prompt("p0", "gcloud projects list")], true)).toBe(0);
    expect(settlePending("bang", [prompt("p1", "<bash-input> gcloud   projects list</bash-input>")], true)).toBe(1);
    expect(pendingFor("bang")).toHaveLength(0);
  });

  it("leaves a ! line waiting on another command, on the output, and on its own words", () => {
    notePending("bang-other", "!ls -la", Date.now());
    expect(settlePending("bang-other", [prompt("p1", "<bash-input>ls</bash-input>")], true)).toBe(0);
    expect(settlePending("bang-other", [prompt("p2", "<bash-stdout>ls -la</bash-stdout><bash-stderr></bash-stderr>")], true)).toBe(0);
    expect(settlePending("bang-other", [prompt("p3", "<bash-input> ls -la</bash-input>")], true)).toBe(1);
    // Words that are not a ! line never settle on a shell line.
    notePending("bang-words", "ls -la", Date.now());
    expect(settlePending("bang-words", [prompt("p4", "<bash-input> ls -la</bash-input>")], true)).toBe(0);
  });

  it("lets a send with words and a picture settle on the words, whatever marker leads them", () => {
    notePending("j", "what is this", Date.now(), 1);
    expect(settlePending("j", [prompt("p1", "[Image #1] what is this")], true)).toBe(1);
  });

  it("says how far back a waiting send could sit, and when a page has read past it", () => {
    const sentAt = Date.now();
    expect(waitingSince("k")).toBeUndefined();
    notePending("k", "first", sentAt);
    notePending("k", "second", sentAt + 5000);
    const since = waitingSince("k")!;
    expect(since).toBe(sentAt - SKEW_MS);
    expect(readPast([prompt("new", "x", sentAt)], since)).toBe(false);
    expect(readPast([prompt("old", "x", since - 1), prompt("new", "x", sentAt)], since)).toBe(true);
    // A page with no stamps proves nothing, so the reach goes on.
    expect(readPast([prompt("bare", "x")], since)).toBe(false);
    settlePending("k", [prompt("p1", "first", sentAt), prompt("p2", "second", sentAt + 5000)], false);
    expect(waitingSince("k")).toBeUndefined();
  });
});

// Claude Code keeps a multi-line send between pasted_content tags. This is the
// shape a real claude transcript holds, as the daemon trims it onto the wire.
describe("a multi-line send the harness took as a paste", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  const sent = "On mobile I just got a popup.\n3 problems.\n\n1. it floats\n2. it says open";
  const wire = { id: "u9", kind: "prompt", text: `<pasted_content id="33d7">\n${sent}\n</pasted_content id="33d7">` };

  it("decodes to the words the person typed, without the tags", () => {
    expect(decodeItem(wire)?.text).toBe(sent);
  });

  it("settles the send, so no warning shows on a message the seat took", () => {
    notePending("paste", sent);
    expect(settlePending("paste", [decodeItem(wire)!], true)).toBe(1);
    vi.advanceTimersByTime(UNSENT_AFTER_MS + 1);
    expect(pendingFor("paste")).toHaveLength(0);
  });

  it("still warns when the seat never took the send", () => {
    notePending("dropped", sent);
    settlePending("dropped", [decodeItem({ ...wire, text: `<pasted_content id="1a2b">\nsomething else entirely\n</pasted_content id="1a2b">` })!], true);
    vi.advanceTimersByTime(UNSENT_AFTER_MS);
    expect(pendingFor("dropped")[0]?.state).toBe("unsent");
  });

  it("leaves a reply that quotes the tags as it is", () => {
    const reply = { id: "r1", kind: "reply", text: 'A paste reads `<pasted_content id="x">`.' };
    expect(decodeItem(reply)?.text).toBe(reply.text);
    expect(unwrapPasted("no tags here\n\n\nat all")).toBe("no tags here\n\n\nat all");
  });
});

describe("compose sends (COI-4414)", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("is not confirmed only until the host's receipt, and a receipt ends it", () => {
    notePending("c1", "words", Date.now(), 0, [], "send-id-0001");
    markLost("c1", "send-id-0001");
    expect(pendingFor("c1")[0]?.state).toBe("dropped");
    noteReceipt("c1", "send-id-0001", { state: "queued" });
    expect(pendingFor("c1")[0]?.state).toBe("pending");
    // A link lost after the receipt says nothing: the host holds it.
    markLost("c1", "send-id-0001");
    expect(pendingFor("c1")[0]?.state).toBe("pending");
  });

  it("is judged by its receipt, not by the time input went out", () => {
    notePending("c2", "words", Date.now(), 0, [], "send-id-0002");
    markDropped("c2", Date.now() + 1000);
    expect(pendingFor("c2")[0]?.state).toBe("pending");
  });

  it("holds behind a card without calling it unsent, and a retry repeats its id", () => {
    notePending("c3", "words", Date.now(), 0, [], "send-id-0003");
    noteReceipt("c3", "send-id-0003", { state: "held" });
    vi.advanceTimersByTime(UNSENT_AFTER_MS * 2);
    expect(pendingFor("c3")[0]?.state).toBe("pending");
    markLost("c3", "send-id-0003");
    const id = pendingFor("c3")[0]!.id;
    expect(retrySend(id)?.sendId).toBe("send-id-0003");
  });

  it("fails on the host's word, and its retry is a new send", () => {
    notePending("c4", "words", Date.now(), 0, [], "send-id-0004");
    noteReceipt("c4", "send-id-0004", { state: "failed", reason: "no seat" });
    expect(pendingFor("c4")[0]).toMatchObject({ state: "failed", receipt: { reason: "no seat" } });
    const retried = retrySend(pendingFor("c4")[0]!.id);
    expect(retried?.sendId).not.toBe("send-id-0004");
    expect(retried?.sendId).toMatch(/^[A-Za-z0-9_-]{8,64}$/);
    expect(pendingFor("c4")[0]?.state).toBe("pending");
  });
});
