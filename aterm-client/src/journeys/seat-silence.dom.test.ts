// COI-3517: a seat that starts waiting makes no sound, even with Sound on.
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, pause, SEATS, startBed, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

it("plays no chime for another seat asking, whatever the Sound switch says", async () => {
  let tones = 0;
  class Context {
    state = "running";
    currentTime = 0;
    destination = {};
    resume = async () => {};
    createGain = () => ({ gain: { value: 0, setValueAtTime() {}, linearRampToValueAtTime() {}, exponentialRampToValueAtTime() {} }, connect: (node: object) => node });
    createOscillator = () => (tones++, { type: "sine", frequency: { value: 0, setValueAtTime() {} }, connect: (node: object) => node, start() {}, stop() {} });
  }
  bed = await startBed();
  localStorage.setItem("aterm.attention.v1", JSON.stringify({ sound: true, visual: true }));
  vi.stubGlobal("AudioContext", Context);
  await bed.openSeat(SEATS.imp);
  // The first tap is what lets a page make a sound.
  fireEvent.pointerDown(document.body);
  fireEvent.click(document.body);
  await pause(400);
  bed.mock.push({
    type: "ask",
    ask: { id: "quiet-1", session: SEATS.beetle.id, header: "Scope", question: "Ship it?", options: [{ label: "Yes", description: "" }, { label: "No", description: "" }], allow_other: false, multi: false },
  });
  await pause(800);
  expect(tones, "oscillators started for a waiting seat").toBe(0);
});
