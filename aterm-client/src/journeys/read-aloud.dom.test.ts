// COI-6042: the Android app reads each new reply aloud, with a toggle and a stop.
// The app is faked at `window.__TAURI__`, as in android-app-pick.dom.test.ts.
import { afterEach, expect, it } from "vitest";
import { enableFeatures, fireEvent, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
const scope = globalThis as unknown as { __TAURI__?: unknown };
afterEach(async () => {
  delete scope.__TAURI__;
  localStorage.clear();
  await bed.stop();
});

const ANDROID = "Mozilla/5.0 (Linux; Android 15; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Mobile Safari/537.36";
const REPLY = "## Done\n\nI ran `just test` and **all** of it passed.";
const SAID = "Done I ran just test and all of it passed.";

function fakeApp(engine = true) {
  const heard = { spoken: [] as { id: string; text: string }[], stops: 0, phase: "idle" };
  Object.defineProperty(navigator, "userAgent", { value: ANDROID, configurable: true });
  scope.__TAURI__ = {
    core: {
      invoke: async (command: string, args?: { id: string; text: string }) => {
        if (command === "plugin:speak|available") return { available: engine, engine: "fake", voices: 1 };
        if (command === "plugin:speak|speak") return (heard.spoken.push(args!), (heard.phase = "speaking"), { id: args!.id });
        if (command === "plugin:speak|stop") return (heard.stops++, (heard.phase = "idle"), null);
        if (command === "plugin:speak|poll") return { phase: heard.phase };
        if (command === "plugin:sharetarget|take") return { files: [], skipped: [], text: null };
        throw new Error(`no ${command}`);
      },
    },
  };
  return heard;
}

const toggle = () => screen.queryByRole("button", { name: "Read replies aloud" });

it("reads a new reply once the toggle is on, stops at once on Stop, and reads nothing once it is off", async () => {
  bed = await startBed({ device: "phone" });
  const heard = fakeApp();
  await enableFeatures(bed, "read-aloud");
  bed.mock.setLastReply(SEATS.imp.id, { text: "An older reply that is already on screen.", ageSeconds: 600 });
  await bed.openSeat(SEATS.imp);
  const button = await until(toggle, "the speaker toggle on the Android app");
  expect(button.getAttribute("aria-pressed")).toBe("false");

  fireEvent.click(button);
  await until(() => toggle()?.getAttribute("aria-pressed") === "true", "the toggle on");
  expect(heard.spoken, "the reply already on screen is not read").toEqual([]);

  bed.mock.setLastReply(SEATS.imp.id, { text: REPLY, ageSeconds: 5 });
  await until(() => heard.spoken.length > 0, "the new reply spoken");
  expect(heard.spoken[0]!.text, "its words, with the markup dropped").toBe(SAID);
  fireEvent.click(await until(() => screen.queryByRole("button", { name: "Stop reading" }), "Stop while it speaks"));
  await until(() => heard.stops > 0, "the plugin stopped");
  await until(() => screen.queryByRole("button", { name: "Stop reading" }) === null, "Stop to go away");

  const spoken = heard.spoken.length;
  fireEvent.click(toggle()!);
  await until(() => toggle()?.getAttribute("aria-pressed") === "false", "the toggle off");
  bed.mock.setLastReply(SEATS.imp.id, { text: "A third reply, which nobody asked to hear.", ageSeconds: 5 });
  await until(() => document.body.textContent?.includes("A third reply"), "the third reply on screen");
  expect(heard.spoken.length, "nothing is spoken with the toggle off").toBe(spoken);
});

it.each([
  ["a browser, which has no speech plugin", false],
  ["the app with no engine", true],
] as const)("shows no speaker toggle in %s", async (_name, inApp) => {
  bed = await startBed({ device: "phone" });
  if (inApp) fakeApp(false);
  await enableFeatures(bed, "read-aloud");
  await bed.openSeat(SEATS.imp);
  await until(() => document.querySelector(".xterm"), "the seat");
  expect(toggle()).toBeNull();
});
