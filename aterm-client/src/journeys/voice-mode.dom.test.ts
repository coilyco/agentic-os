// COI-6045: the hands-free turn loop. The app is faked at `window.__TAURI__`, as in
// read-aloud.dom.test.ts, and the listen plugin is a queue the test pushes phrases onto.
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
const SLOW = 6000;

interface Phone {
  spoken: string[];
  speakStops: number;
  listenStops: number;
  listenStarts: number;
  phase: string;
  said(text: string): void;
  stopListening(error?: number): void;
  refuseStart?: { code: string; message: string };
  refuseSpeak?: { code: string; message: string };
}

function fakePhone(): Phone {
  const log: { seq: number; text: string }[] = [];
  let listening = false;
  let error: number | null = null;
  const phone: Phone = {
    spoken: [],
    speakStops: 0,
    listenStops: 0,
    listenStarts: 0,
    phase: "idle",
    said: (text) => void log.push({ seq: log.length + 1, text }),
    stopListening: (code) => {
      listening = false;
      error = code ?? null;
    },
  };
  Object.defineProperty(navigator, "userAgent", { value: ANDROID, configurable: true });
  scope.__TAURI__ = {
    core: {
      invoke: async (command: string, args?: { id?: string; text?: string; after?: number }) => {
        if (command === "plugin:listen|available") return { available: true, permission: "prompt" };
        if (command === "plugin:listen|start") {
          if (phone.refuseStart) throw phone.refuseStart;
          phone.listenStarts++;
          listening = true;
          error = null;
          return null;
        }
        if (command === "plugin:listen|poll") {
          const after = args?.after ?? 0;
          return { listening, phrases: log.filter((phrase) => phrase.seq > after), seq: log.length, error };
        }
        if (command === "plugin:listen|stop") return (phone.listenStops++, (listening = false), null);
        if (command === "plugin:speak|available") return { available: true, engine: "fake", voices: 1 };
        if (command === "plugin:speak|speak") {
          if (phone.refuseSpeak) throw phone.refuseSpeak;
          return (phone.spoken.push(args!.text!), (phone.phase = "speaking"), { id: args!.id });
        }
        if (command === "plugin:speak|stop") return (phone.speakStops++, (phone.phase = "idle"), null);
        if (command === "plugin:speak|poll") return { phase: phone.phase };
        if (command === "plugin:sharetarget|take") return { files: [], skipped: [], text: null };
        throw new Error(`no ${command}`);
      },
    },
  };
  return phone;
}

const voice = () => screen.queryByRole("button", { name: "Talk hands-free" });
const note = () => document.querySelector(".voice .note")?.textContent ?? "";
const typed = () => bed.mock.typed(SEATS.imp.id).join("");

async function begin(): Promise<Phone> {
  bed = await startBed({ device: "phone" });
  const phone = fakePhone();
  await enableFeatures(bed, "voice-mode");
  await bed.openSeat(SEATS.imp);
  fireEvent.click(await until(voice, "the voice mode button on the Android app"));
  return phone;
}

it("runs listen, send, wait, speak, listen, and never hears the phone's own voice", async () => {
  const phone = await begin();
  await until(() => note() === "Listening.", "listening");
  expect(voice()!.getAttribute("aria-pressed")).toBe("true");

  phone.said("run the tests");
  await until(() => typed().includes("run the tests"), "the phrase sent to the seat", SLOW);
  expect(phone.spoken, "nothing is spoken before the seat replies").toEqual([]);
  await until(() => note().startsWith("Sent."), "waiting for the reply");

  bed.mock.setLastReply(SEATS.imp.id, { text: "## Done\n\nAll **12** tests passed.", ageSeconds: 1 });
  await until(() => phone.spoken.length === 1, "the reply spoken", SLOW);
  expect(phone.spoken[0], "its words, markup dropped").toBe("Done All 12 tests passed.");
  await until(() => note() === "Speaking the reply.", "speaking");

  phone.said("done done done");
  await new Promise((resolve) => setTimeout(resolve, 1200));
  expect(typed(), "what the phone heard while it spoke is not sent").not.toContain("done done done");

  phone.phase = "done";
  await until(() => note() === "Listening.", "listening again", SLOW);
  await new Promise((resolve) => setTimeout(resolve, 2200));
  phone.said("and the lint");
  await until(() => typed().includes("and the lint"), "the second turn sent", SLOW);
  expect(phone.listenStops, "the microphone stayed on across the turn, for the screen-off case").toBe(0);
});

it("stops on the stop control, and says so", async () => {
  const phone = await begin();
  await until(() => note() === "Listening.", "listening");
  fireEvent.click(voice()!);
  await until(() => voice()!.getAttribute("aria-pressed") === "false", "voice mode off");
  expect(note()).toBe("Stopped.");
  expect(phone.listenStops).toBeGreaterThan(0);
  expect(phone.speakStops).toBeGreaterThan(0);
  phone.said("after the stop");
  await new Promise((resolve) => setTimeout(resolve, 1200));
  expect(typed()).not.toContain("after the stop");
});

it.each([
  ["a denied microphone", { code: "denied", message: "x" }, "The microphone permission was denied."],
  ["a refused notification", { code: "notifications_denied", message: "x" }, "listening needs its notification"],
] as const)("stops on %s, in words", async (_name, refusal, words) => {
  bed = await startBed({ device: "phone" });
  const phone = fakePhone();
  phone.refuseStart = refusal;
  await enableFeatures(bed, "voice-mode");
  await bed.openSeat(SEATS.imp);
  fireEvent.click(await until(voice, "the voice mode button"));
  await until(() => note().includes(words), "the reason");
  expect(voice()!.getAttribute("aria-pressed")).toBe("false");
});

it("stops when another app holds the audio, before and during a reply", async () => {
  const phone = await begin();
  await until(() => note() === "Listening.", "listening");
  phone.refuseSpeak = { code: "focus", message: "Another app holds the audio." };
  phone.said("first");
  await until(() => typed().includes("first"), "sent", SLOW);
  bed.mock.setLastReply(SEATS.imp.id, { text: "A reply.", ageSeconds: 1 });
  await until(() => note() === "Stopped. Another app holds the audio.", "the focus stop", SLOW);
  expect(voice()!.getAttribute("aria-pressed")).toBe("false");
});

it("stops when audio focus is lost mid-reply", async () => {
  const phone = await begin();
  await until(() => note() === "Listening.", "listening");
  phone.said("first");
  await until(() => typed().includes("first"), "sent", SLOW);
  bed.mock.setLastReply(SEATS.imp.id, { text: "A long reply.", ageSeconds: 1 });
  await until(() => note() === "Speaking the reply.", "speaking", SLOW);
  await new Promise((resolve) => setTimeout(resolve, 700));
  phone.phase = "idle";
  await until(() => note() === "Stopped. Another app took the audio.", "the focus loss", SLOW);
});

it("stops when listening ends under it, and when the seat closes", async () => {
  const phone = await begin();
  await until(() => note() === "Listening.", "listening");
  phone.stopListening(5);
  await until(() => note().includes("recognizer stopped (error 5)"), "the recognizer stop", SLOW);
  fireEvent.click(voice()!);
  await until(() => note() === "Listening.", "listening again");
  bed.mock.endSession(SEATS.imp.id);
  // The seat's panel is gone with it, so the words wait where a closed seat's do.
  fireEvent.click(await until(() => screen.queryByRole("button", { name: /Seats, starting a seat, hosts and settings/ }), "the seats button"));
  await until(() => screen.queryByText("Voice mode stopped. Imp-Dragonfly closed."), "the closed-seat words", SLOW);
  expect(phone.listenStops).toBeGreaterThan(0);
});

it.each([["a browser, with no listen plugin", false]] as const)("shows no voice button in %s", async () => {
  bed = await startBed({ device: "phone" });
  await enableFeatures(bed, "voice-mode");
  await bed.openSeat(SEATS.imp);
  await until(() => document.querySelector(".xterm"), "the seat");
  expect(voice()).toBeNull();
});
