// COI-6268: opt-in features live in Settings, off until the person turns them on, and a
// seat shows nothing of an off one. The app is faked at `window.__TAURI__`, as in
// read-aloud.dom.test.ts.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
const scope = globalThis as unknown as { __TAURI__?: unknown };
afterEach(async () => {
  delete scope.__TAURI__;
  localStorage.clear();
  await bed.stop();
});

const ANDROID = "Mozilla/5.0 (Linux; Android 15; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Mobile Safari/537.36";

function fakeApp(): void {
  Object.defineProperty(navigator, "userAgent", { value: ANDROID, configurable: true });
  scope.__TAURI__ = {
    core: {
      invoke: async (command: string) => {
        if (command === "plugin:speak|available") return { available: true, engine: "fake", voices: 1 };
        if (command === "plugin:listen|available") return { available: true };
        if (command === "plugin:speak|poll") return { phase: "idle" };
        if (command === "plugin:sharetarget|take") return { files: [], skipped: [], text: null };
        throw new Error(`no ${command}`);
      },
    },
  };
}

const readAloud = () => screen.queryByRole("button", { name: "Read replies aloud" });
const voice = () => screen.queryByRole("button", { name: "Talk hands-free" });

async function settings(): Promise<HTMLElement> {
  await bed.reload();
  fireEvent.click(await bed.host());
  const home = await screen.findByRole("region", { name: "Seats" });
  fireEvent.click(within(home).getByRole("button", { name: "Settings" }));
  return until(() => screen.queryByRole("region", { name: "Settings" }), "the Settings page");
}

it("lists Read aloud and Voice mode off, and a seat shows neither", async () => {
  bed = await startBed({ device: "phone" });
  fakeApp();
  const page = await settings();
  const section = within(page).getByRole("heading", { name: "Features" }).closest("section")!;
  const read = within(section).getByRole("switch", { name: "Read aloud" }) as HTMLInputElement;
  const talk = within(section).getByRole("switch", { name: "Voice mode" }) as HTMLInputElement;
  expect([read.checked, talk.checked], "both start off").toEqual([false, false]);

  fireEvent.click(within(page).getByRole("button", { name: "Back" }));
  await bed.openSeat(SEATS.imp);
  await until(() => document.querySelector(".xterm"), "the seat");
  expect([readAloud(), voice()], "no row for an off feature").toEqual([null, null]);
});

it("brings a row back when its switch is turned on, and only that row", async () => {
  bed = await startBed({ device: "phone" });
  fakeApp();
  const page = await settings();
  fireEvent.click(within(page).getByRole("switch", { name: "Read aloud" }));
  expect(localStorage.getItem("aterm.features.v1")).toBe('{"read-aloud":true}');
  fireEvent.click(within(page).getByRole("button", { name: "Back" }));
  await bed.openSeat(SEATS.imp);
  await until(readAloud, "the Read aloud row once its switch is on");
  expect(voice(), "Voice mode stays off").toBeNull();
});

it("turning Read aloud off clears its own on/off, so turning it on again starts quiet", async () => {
  bed = await startBed({ device: "phone" });
  localStorage.setItem("aterm.features.v1", '{"read-aloud":true}');
  localStorage.setItem("treehouse.read-aloud", "on");
  const page = await settings();
  fireEvent.click(within(page).getByRole("switch", { name: "Read aloud" }));
  expect(localStorage.getItem("treehouse.read-aloud")).toBeNull();
  expect(localStorage.getItem("aterm.features.v1")).toBe("{}");
});
