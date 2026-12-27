import { describe, expect, it, vi } from "vitest";
import { deliver, sendToSeat, type SendIo } from "./share-send";

function rig() {
  const typed: [string, string][] = [];
  const queue: { run: () => void; ms: number }[] = [];
  const io: SendIo = { input: (id, data) => typed.push([id, data]), later: (run, ms) => queue.push({ run, ms }) };
  return { io, typed, queue };
}
const file = (name: string) => new File([new Uint8Array([1])], name, { type: "image/png" });
const images = (upload: (id: string, image: Blob) => Promise<string>) => ({ images: { maxBytes: 3_000_000, upload } });

describe("sendToSeat", () => {
  it("pastes each path alone, then the words naming each path, then Enter a beat later", async () => {
    const { io, typed, queue } = rig();
    const upload = vi.fn(async (_id: string, image: Blob) => `/images/${(image as File).name}`);
    const line = await sendToSeat(images(upload), io, { id: "s1", seat: "claude", paste: true }, " what is this ", [file("a.png"), file("b.png")]);
    expect(upload).toHaveBeenCalledTimes(2);
    expect(typed).toEqual([["s1", "\x1b[200~/images/a.png\x1b[201~"]]);
    queue.forEach((step) => step.run());
    expect(typed.map(([, data]) => data)).toEqual([
      "\x1b[200~/images/a.png\x1b[201~",
      "\x1b[200~/images/b.png\x1b[201~",
      "\x1b[200~[Attached image 1 of 2: /images/a.png] [Attached image 2 of 2: /images/b.png] what is this\x1b[201~",
      "\r",
    ]);
    expect(queue.map((step) => step.ms)).toEqual([200, 400, 700]);
    expect(line).toBeNull();
  });

  it("types the escaped path and the words on one line for a seat with no bracketed paste, and says goose cannot attach", async () => {
    const { io, typed } = rig();
    const line = await sendToSeat(images(async () => "/tmp/my images/a.png"), io, { id: "s2", seat: "goose", paste: false }, "hi\nthere", [file("a.png")]);
    expect(typed).toEqual([["s2", "/tmp/my\\ images/a.png hi there\r"]]);
    expect(line).toContain("goose does not attach images");
  });

  it("sends nothing at all when an upload fails, so the caller keeps its screenshot and words", async () => {
    const { io, typed, queue } = rig();
    const upload = vi.fn().mockResolvedValueOnce("/images/a.png").mockRejectedValueOnce(new Error("The host took that as over 3 MB."));
    await expect(sendToSeat(images(upload), io, { id: "s1", seat: "claude", paste: true }, "x", [file("a.png"), file("b.png")])).rejects.toThrow("over 3 MB");
    expect(typed).toEqual([]);
    expect(queue).toEqual([]);
  });

  it("names a video as a file, and pastes no lone path for it", async () => {
    const { io, typed, queue } = rig();
    const files = { maxBytes: 100, upload: async () => "/images/s1/ab-clip.mp4" };
    const line = await sendToSeat({ files }, io, { id: "s1", seat: "goose", paste: true }, "watch this", [new File([new Uint8Array([1])], "clip.mp4", { type: "video/mp4" })]);
    queue.forEach((step) => step.run());
    expect(typed.map(([, data]) => data)).toEqual(["\x1b[200~[Attached file: /images/s1/ab-clip.mp4] watch this\x1b[201~", "\r"]);
    // Nothing here was a picture, so there is no picture for goose to fail to attach.
    expect(line).toBeNull();
  });
});

describe("deliver", () => {
  it("holds the Enter when the guard says a menu opened since", () => {
    const { io, typed, queue } = rig();
    deliver(io, { id: "s1", seat: "claude", paste: true }, "hi", ["/images/a.png"], () => false);
    queue.forEach((step) => step.run());
    const sent = typed.map(([, data]) => data);
    expect(sent).toHaveLength(2);
    expect(sent).not.toContain("\r");
  });
});

/** A rig that keeps the id each frame carried. */
function idRig() {
  const typed: [string, string, string | undefined][] = [];
  const queue: { run: () => void }[] = [];
  const io: SendIo = { input: (id, data, inputId) => typed.push([id, data, inputId]), later: (run) => queue.push({ run }) };
  return { io, typed, queue };
}

describe("deliver with an input base", () => {
  it("gives each frame of one send its own id, and the same ones on a resend", () => {
    const frames = () => {
      const { io, typed, queue } = idRig();
      deliver(io, { id: "s1", seat: "claude", paste: true }, "hi", ["/images/a.png"], () => true, "base-0001");
      queue.forEach((step) => step.run());
      return typed;
    };
    const first = frames();
    expect(first.length).toBeGreaterThan(1);
    expect(frames()).toEqual(first);
    expect(new Set(first.map((one) => one[2])).size).toBe(first.length);
    expect(first.every((one) => String(one[2]).startsWith("base-0001-"))).toBe(true);
  });

  it("sends no id when there is no base", () => {
    const { io, typed, queue } = idRig();
    deliver(io, { id: "s1", seat: "claude", paste: true }, "hi", []);
    queue.forEach((step) => step.run());
    expect(typed.every((one) => one[2] === undefined)).toBe(true);
  });
});
