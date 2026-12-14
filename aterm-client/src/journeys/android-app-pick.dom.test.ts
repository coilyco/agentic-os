// COI-3739: the app's picker has no type filter, so Android opens its file browser and
// not the Photo Picker. The app is faked at `window.__TAURI__`.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
const scope = globalThis as unknown as { __TAURI__?: unknown };
afterEach(async () => {
  delete scope.__TAURI__;
  await bed.stop();
});

const ANDROID = "Mozilla/5.0 (Linux; Android 15; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Mobile Safari/537.36";
const PIXEL = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==", "base64");
const PICKER = 'form.composer input[type="file"]';

async function open(inApp: boolean) {
  bed = await startBed({ device: "phone", images: true });
  if (inApp) {
    Object.defineProperty(navigator, "userAgent", { value: ANDROID, configurable: true });
    scope.__TAURI__ = {
      core: {
        invoke: async (command: string) => {
          if (command === "plugin:sharetarget|take") return { files: [], skipped: [], text: null };
          throw new Error(`no ${command}`);
        },
      },
    };
  }
  await bed.openSeat(SEATS.imp);
  return document.querySelector<HTMLInputElement>(PICKER)!;
}

// jsdom's file list is read-only, so the picked file is put on it as a browser would.
const pick = (picker: HTMLInputElement, file: File) => {
  Object.defineProperty(picker, "files", { value: [file], configurable: true });
  fireEvent.change(picker);
};

it("in the Android app, Add image opens a picker with no type filter, and a picked PNG reaches the seat", async () => {
  const picker = await open(true);
  expect(picker.getAttribute("accept"), "no filter, so Android opens its file browser and not the Photo Picker").toBeNull();
  pick(picker, new File([PIXEL], "Screenshot_1.png", { type: "image/png" }));
  await screen.findByRole("button", { name: "Remove image 1" });
  fireEvent.click(document.querySelector("form.composer button.primary")!);
  await expect.poll(() => bed.mock.uploads.length).toBe(1);
  expect(bed.mock.uploads[0]!.bytes.equals(PIXEL)).toBe(true);
});

it("in the Android app, a file that is not an image is refused in words, and nothing is uploaded", async () => {
  const picker = await open(true);
  pick(picker, new File(["%PDF-1.4"], "notes.pdf", { type: "application/pdf" }));
  await until(() => document.querySelector("form.composer")?.textContent?.includes("notes.pdf was left out. This host takes PNG, JPEG, GIF and WebP pictures only"), "the refusal in words");
  expect(screen.queryByRole("button", { name: "Remove image 1" })).toBeNull();
  expect(bed.mock.uploads).toHaveLength(0);
});

it("a browser keeps the image filter on Add image", async () => {
  const picker = await open(false);
  expect(picker.getAttribute("accept")).toBe("image/png,image/jpeg,image/gif,image/webp");
});
