// COI-3460: the composer's mic. The plugin is faked at `window.__TAURI__`, and `poll`
// answers from a script like the phone's recognizer.
import { afterEach, expect, it } from "vitest";
import { composer, fireEvent, pause, pressSend, screen, SEATS, sentTo, startBed, typeInto, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  await bed.stop();
  delete (window as unknown as { __TAURI__?: object }).__TAURI__;
});

const frame = (phase: string, text: string, seq: number, error: number | null = null) => ({ phase, text, error, seq });
const mic = (name: "Dictate" | "Stop dictating") => screen.queryByRole("button", { name });

/** The app with a recognizer: `available`, then one scripted session per `start`. */
function recognizer(script: object[], start?: { code: string; message: string }): void {
  let at = 0;
  let stopped = false;
  (window as unknown as { __TAURI__: object }).__TAURI__ = {
    core: {
      invoke: async (command: string) => {
        if (command === "plugin:dictation|available") return { available: true, permission: "prompt" };
        if (command === "plugin:dictation|start") {
          if (start) throw start;
          at = 0;
          stopped = false;
          return null;
        }
        if (command === "plugin:dictation|poll") return stopped ? script.at(-1) : script[Math.min(at++, script.length - 2)];
        if (command === "plugin:dictation|stop") {
          stopped = true;
          return null;
        }
        return null;
      },
    },
  };
}

async function open(): Promise<void> {
  bed = await startBed({ device: "phone" });
  await bed.openSeat(SEATS.imp);
}

it("puts spoken words in the composer, editable, and sends the edit", async () => {
  recognizer([frame("listening", "", 1), frame("listening", "run the", 2), frame("listening", "run the gate", 3), frame("done", "run the gate please", 4)]);
  await open();
  typeInto(composer(), "seat:");
  fireEvent.click(await until(() => mic("Dictate"), "the mic"));
  const stop = await until(() => mic("Stop dictating"), "the stop button");
  expect(stop.getAttribute("aria-pressed")).toBe("true");
  // Words show while the person is still talking, after what was already typed.
  await until(() => composer().value === "seat: run the gate", "the words so far");
  fireEvent.click(stop);
  await until(() => composer().value === "seat: run the gate please", "the final words");
  await until(() => mic("Dictate")?.getAttribute("aria-pressed") === "false", "the mic to rest");
  expect(sentTo(bed), "something reached the seat before Send").toBe("");
  typeInto(composer(), "seat: run the gate now");
  await pressSend();
  await until(() => sentTo(bed).includes("seat: run the gate now"), "the sent words");
});

it("keeps the keyboard's text when typing while it listens, and drops later speech", async () => {
  recognizer([frame("listening", "", 1), frame("listening", "first words", 2), frame("done", "first words and more", 3)]);
  await open();
  fireEvent.click(await until(() => mic("Dictate"), "the mic"));
  await until(() => composer().value === "first words", "the first words");
  typeInto(composer(), "first words!");
  await until(() => mic("Dictate") && !mic("Stop dictating"), "dictation to end");
  await pause(300);
  expect(composer().value).toBe("first words!");
});

it("says in words that the microphone is refused, and leaves the draft alone", async () => {
  recognizer([frame("idle", "", 0)], { code: "denied", message: "no mic" });
  await open();
  typeInto(composer(), "keep me");
  fireEvent.click(await until(() => mic("Dictate"), "the mic"));
  await until(() => screen.queryByRole("alert")?.textContent?.includes("The microphone is not allowed for this app"), "the refusal");
  expect(composer().value).toBe("keep me");
});

it("shows a browser no mic button", async () => {
  await open();
  expect(composer()).toBeTruthy();
  expect(mic("Dictate")).toBeNull();
});
