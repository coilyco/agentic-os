import { describe, expect, it, vi } from "vitest";
import { MAX_ATTACHMENTS, prepare, refusalFor, SINGLE_FRAME_BYTES, uploadAll, uploadLine, type Channels, type Source } from "./attach";

const file = (name: string, type: string, size = 1) => new File([new Uint8Array(size)], name, { type });
const host = () => {
  const image = vi.fn(async (_id: string, blob: Blob) => `/images/${(blob as File).name}`);
  const other = vi.fn(async (_id: string, source: Source, progress: (sent: number) => void) => {
    progress(source.size);
    return `/files/${source.name}`;
  });
  return { image, other, channels: { images: { maxBytes: 10, upload: image }, files: { maxBytes: 100, upload: other } } satisfies Channels };
};

describe("which route a file takes", () => {
  it("sends a picture that fits as a picture, and everything else as a file", async () => {
    const { image, other, channels } = host();
    const paths = await uploadAll(channels, "s1", [file("a.png", "image/png"), file("b.mp4", "video/mp4"), file("c.gif", "image/gif", 50)]);
    expect(paths).toEqual(["/images/a.png", "/files/b.mp4", "/files/c.gif"]);
    expect(image).toHaveBeenCalledTimes(1);
    expect(other).toHaveBeenCalledTimes(2);
  });

  it("sends a picture over one frame in pieces, named as a picture, and a small one whole (COI-6423)", async () => {
    const image = vi.fn(async () => "/images/whole.jpg");
    const other = vi.fn(async (_id: string, source: Source) => `/files/${source.name}`);
    const channels: Channels = { images: { maxBytes: 3_000_000, upload: image }, files: { maxBytes: 100_000_000, upload: other } };
    const paths = await uploadAll(channels, "s1", [file("whole.jpg", "image/jpeg", SINGLE_FRAME_BYTES), file("IMG_1.JPG", "image/jpeg", SINGLE_FRAME_BYTES + 1), file("", "image/png", 2_000_000), file("cam", "image/webp", 800_000)]);
    expect(paths).toEqual(["/images/whole.jpg", "/files/IMG_1.JPG", "/files/image.png", "/files/cam.webp"]);
    expect(image).toHaveBeenCalledTimes(1);
    expect(refusalFor(file("p.png", "image/png", 2_000_000), channels)).toBeNull();
  });

  it("keeps one frame for a picture when the host takes no files", async () => {
    const image = vi.fn(async () => "/images/p.png");
    await uploadAll({ images: { maxBytes: 3_000_000, upload: image } }, "s1", [file("p.png", "image/png", 2_000_000)]);
    expect(image).toHaveBeenCalledTimes(1);
  });

  it("says why a host cannot take a file, naming the file and the cap", () => {
    const { channels } = host();
    expect(refusalFor(file("big.zip", "application/zip", 101), channels)).toBe("big.zip is 101 B, over the 100 B this host takes.");
    expect(refusalFor(file("folder", "", 0), channels)).toContain("empty, or it is a folder");
    expect(refusalFor(file("a.pdf", "application/pdf"), { images: channels.images })).toContain("pictures only");
    expect(refusalFor(file("a.pdf", "application/pdf"), {})).toContain("cannot take attachments");
    expect(refusalFor(file("a.pdf", "application/pdf"), channels)).toBeNull();
  });

  it("stops at the most one message carries and keeps the first refusal", async () => {
    const { channels } = host();
    const out = await prepare([file("big.zip", "application/zip", 101), file("a.txt", "text/plain")], MAX_ATTACHMENTS - 1, channels);
    expect(out.ready.map((source) => source.name)).toEqual(["a.txt"]);
    expect(out.refusal).toContain("big.zip");
    const full = await prepare([file("b.txt", "text/plain")], MAX_ATTACHMENTS, channels);
    expect(full.ready).toEqual([]);
    expect(full.refusal).toContain("attachments at most");
  });

  it("uploads nothing when a message is over the seat's whole budget", async () => {
    const { channels, other } = host();
    const budget: Channels = { files: { ...channels.files, budgetBytes: 150 } };
    const sending = uploadAll(budget, "s1", [file("a.zip", "application/zip", 80), file("b.zip", "application/zip", 80)]);
    await expect(sending).rejects.toThrow("These come to 160 B, over the 150 B this host holds for one seat.");
    expect(other).not.toHaveBeenCalled();
  });

  it("names no path once cancelled, so nothing half sends", async () => {
    const { channels, other } = host();
    const abort = new AbortController();
    other.mockImplementationOnce(async () => (abort.abort(), "/files/one"));
    const sending = uploadAll(channels, "s1", [file("one.txt", "text/plain"), file("two.txt", "text/plain")], undefined, undefined, abort.signal);
    await expect(sending).rejects.toThrow("Upload cancelled.");
    expect(other).toHaveBeenCalledTimes(1);
  });
});

describe("uploadLine", () => {
  const at = { done: 0, total: 1, name: "screen.mp4", bytes: 80_000_000 };

  it("names the file, its size, and how far it has got", () => {
    expect(uploadLine({ ...at, sent: 0 })).toBe("Uploading screen.mp4, 80 MB.");
    expect(uploadLine({ ...at, sent: 33_900_000 })).toBe("Uploading screen.mp4, 42% of 80 MB.");
    expect(uploadLine({ ...at, total: 3, done: 1, sent: 0 })).toBe("Uploading 2 of 3, screen.mp4, 80 MB.");
    expect(uploadLine(null)).toBe("Sending your message.");
  });
});
