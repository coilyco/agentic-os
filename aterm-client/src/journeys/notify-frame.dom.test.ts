// COI-3517: the coordinator seat's ping sounds and raises a notice, once per id.
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, pause, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  await bed.stop();
  vi.unstubAllGlobals();
});

const ping = (id: string) => ({
  type: "notify",
  notify: { id, session: SEATS.griffin.id, role: "prod-director", identity: "Griffin-Goose", title: "Decision needed", body: "Pick the order", at: new Date().toISOString() },
});

it("plays the chime and shows a notice for a notify frame, and the same id does it once", async () => {
  let tones = 0;
  const notes: { title: string; options: { body: string; tag: string } }[] = [];
  class Context {
    state = "running";
    currentTime = 0;
    destination = {};
    resume = async () => {};
    createGain = () => ({ gain: { value: 0, setValueAtTime() {}, linearRampToValueAtTime() {}, exponentialRampToValueAtTime() {} }, connect: (node: object) => node });
    createOscillator = () => (tones++, { type: "sine", frequency: { value: 0, setValueAtTime() {} }, connect: (node: object) => node, start() {}, stop() {} });
  }
  class Notice {
    static permission = "granted";
    static requestPermission = async () => "granted";
    constructor(title: string, options: { body: string; tag: string }) {
      notes.push({ title, options });
    }
  }
  bed = await startBed();
  vi.stubGlobal("AudioContext", Context);
  vi.stubGlobal("Notification", Notice);
  await bed.openSeat(SEATS.imp);
  // The first tap is what lets a page make a sound.
  fireEvent.pointerDown(document.body);
  fireEvent.click(document.body);
  await pause(300);

  expect(tones, "quiet before any ping").toBe(0);
  bed.mock.push(ping("n1"));
  await until(() => tones > 0, "the chime");
  const first = tones;
  expect(notes, "one notice").toHaveLength(1);
  expect(notes[0]).toEqual({ title: "Decision needed", options: expect.objectContaining({ body: "Pick the order", tag: `aterm-${SEATS.griffin.id}` }) });

  bed.mock.push(ping("n1"));
  await pause(800);
  expect(tones, "the same id chimed again").toBe(first);
  expect(notes, "the same id notified again").toHaveLength(1);

  bed.mock.push(ping("n2"));
  await until(() => notes.length === 2, "a new id to notify");
});
