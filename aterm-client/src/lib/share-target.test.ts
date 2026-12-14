import { describe, expect, it, vi } from "vitest";
import { parseShared, SHARE_PICTURE_MAX_BYTES, SharedFile, skipWords, takeShared } from "./share-target";

const PNG = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 1, 2]);
const item = (id: string, name: string, mime: string, size = PNG.length) => ({ id, name, mime, size });

/** The plugin's `read` and `release` over one set of bytes. */
const bridge = (bytes = PNG) =>
  vi.fn(async (command: string, args?: Record<string, unknown>) => {
    if (command === "plugin:sharetarget|read") return { data: Buffer.from(bytes.subarray(Number(args!.offset), Number(args!.offset) + Number(args!.length))).toString("base64") };
    return undefined;
  });
const commands = (invoke: ReturnType<typeof bridge>) => invoke.mock.calls.map(([command]) => command.split("|")[1]);

describe("what the plugin returns", () => {
  it("is nothing when nothing waited, so a launch opens no sheet", async () => {
    expect(await parseShared({ files: [], skipped: [], text: null }, bridge())).toBeNull();
    expect(await parseShared(null, bridge())).toBeNull();
    expect(await parseShared("garbage", bridge())).toBeNull();
  });

  it("reads a small picture at once, as a file with its bytes, and lets the copy go", async () => {
    const invoke = bridge();
    const shared = await parseShared({ files: [item("a", "Screenshot_1.png", "image/png")], text: "look at this" }, invoke);
    expect(shared?.text).toBe("look at this");
    const file = shared!.files[0] as File;
    expect(file).toBeInstanceOf(File);
    expect([file.name, file.type]).toEqual(["Screenshot_1.png", "image/png"]);
    expect(Array.from(new Uint8Array(await file.arrayBuffer()))).toEqual(Array.from(PNG));
    expect(commands(invoke)).toEqual(["read", "release"]);
  });

  it("leaves a video where it is until it is sent, then reads only the piece asked for", async () => {
    const invoke = bridge();
    const shared = await parseShared({ files: [item("v", "clip.mp4", "video/mp4")] }, invoke);
    const video = shared!.files[0]!;
    expect(video).toBeInstanceOf(SharedFile);
    expect(invoke).not.toHaveBeenCalled();
    expect(Array.from(new Uint8Array(await video.slice(1, 3).arrayBuffer()))).toEqual([0x50, 0x4e]);
    expect(invoke).toHaveBeenCalledWith("plugin:sharetarget|read", { id: "v", offset: 1, length: 2 });
    video.release!();
    expect(invoke).toHaveBeenLastCalledWith("plugin:sharetarget|release", { ids: ["v"] });
  });

  it("does not read a huge picture into memory", async () => {
    const invoke = bridge();
    const shared = await parseShared({ files: [item("p", "pano.png", "image/png", SHARE_PICTURE_MAX_BYTES + 1)] }, invoke);
    expect(shared!.files[0]).toBeInstanceOf(SharedFile);
    expect(invoke).not.toHaveBeenCalled();
  });

  it("says in words what it left out, for every reason the plugin has", async () => {
    const shared = await parseShared(
      {
        files: [{ name: "nameless" }],
        skipped: [
          { name: "big.mov", reason: "too_big" },
          { name: "gone.png", reason: "unreadable" },
          { name: "eleventh.pdf", reason: "too_many" },
          { name: "full.mp4", reason: "no_space" },
          { name: "odd.png", reason: "from_the_future" },
        ],
      },
      bridge(),
    );
    expect(shared?.files).toEqual([]);
    expect(shared?.notes).toEqual([
      skipWords("nameless", "unreadable"),
      skipWords("big.mov", "too_big"),
      skipWords("gone.png", "unreadable"),
      skipWords("eleventh.pdf", "too_many"),
      skipWords("full.mp4", "no_space"),
      // An unknown reason is read as the cautious one, never dropped.
      skipWords("odd.png", "unreadable"),
    ]);
    expect(shared?.notes[1]).toContain("1000 MB");
  });

  it("opens a sheet for words alone, which is how a link arrives", async () => {
    expect(await parseShared({ files: [], skipped: [], text: "  https://example.com/a " }, bridge())).toEqual({ files: [], text: "https://example.com/a", notes: [] });
  });
});

describe("takeShared", () => {
  it("asks the plugin's take and decodes the answer", async () => {
    const invoke = vi.fn().mockResolvedValue({ files: [item("v", "a.zip", "application/zip")], skipped: [], text: null });
    const shared = await takeShared(invoke);
    expect(invoke).toHaveBeenCalledWith("plugin:sharetarget|take");
    expect(shared?.files).toHaveLength(1);
  });

  it("is null in a browser, and when the call fails, which an app without the plugin also does", async () => {
    expect(await takeShared(null)).toBeNull();
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    expect(await takeShared(vi.fn().mockRejectedValue({ code: "other", message: "boom" }))).toBeNull();
    expect(warn).toHaveBeenCalled();
    warn.mockRestore();
  });
});
