import { describe, expect, it, vi } from "vitest";
import { BrokerError, type TtsRequest } from "./broker";
import { ReadSession, type Device, type Player, type ReadDeps } from "./voice-read";

function rig(over: Partial<ReadDeps> = {}) {
  const asked: TtsRequest[] = [];
  const ends: (() => void)[] = [];
  const events: string[] = [];
  const player: Player = {
    play: () => new Promise<void>((done) => ends.push(done)),
    pause: () => void events.push("pause"),
    resume: () => void events.push("resume"),
    stop: () => {
      events.push("stop");
      for (const end of ends.splice(0)) end();
    },
    fraction: () => 0.5,
  };
  const spoken: string[] = [];
  const device: Device = { available: () => true, speak: async (text, end) => void (spoken.push(text), (device as { finish?: () => void }).finish = end), stop: () => void events.push("device-stop") };
  const synth = { speak: vi.fn(async (request: TtsRequest) => (asked.push(request), { audio: new Blob(["a"]), chars: request.text.length })) };
  const session = new ReadSession({ synth, maxChars: 40, player, device, newId: () => "read-1", ...over });
  const tick = () => new Promise((done) => setTimeout(done, 0));
  return { session, asked, ends, events, spoken, synth, device, tick };
}

const TEXT = "One two three four. Five six seven eight. Nine ten eleven twelve.";

describe("a read aloud", () => {
  it("asks for nothing until a click starts it", async () => {
    const { synth, session } = rig();
    await new Promise((done) => setTimeout(done, 20));
    expect(synth.speak).not.toHaveBeenCalled();
    expect(session.view.phase).toBe("idle");
  });

  it("sends the click as piece 0 of one read, then the next piece while that one plays", async () => {
    const { session, asked, ends, tick } = rig();
    session.start(TEXT, "page");
    await tick();
    expect(asked.map((each) => [each.read_id, each.seq, each.source])).toEqual([["read-1", 0, "page"], ["read-1", 1, "page"]]);
    expect(session.view.phase).toBe("playing");
    ends.shift()!();
    await tick();
    expect(asked.map((each) => each.seq)).toEqual([0, 1, 2]);
    expect(session.view.used).toBe(asked.reduce((sum, each) => sum + each.text.length, 0));
  });

  it("finishes after the last piece, with every character counted as read", async () => {
    const { session, ends, tick } = rig();
    session.start(TEXT, "reply");
    for (let i = 0; i < 3; i++) {
      await tick();
      ends.shift()!();
    }
    await tick();
    expect(session.view).toMatchObject({ phase: "done", voice: "elevenlabs", done: session.view.total });
  });

  it("asks for no further piece while paused, and none after stop", async () => {
    const { session, asked, ends, events, tick } = rig();
    session.start(TEXT, "page");
    await tick();
    session.pause();
    expect(session.view.phase).toBe("paused");
    ends.shift()!();
    await tick();
    expect(asked.map((each) => each.seq), "no piece 2 while paused").toEqual([0, 1]);
    session.resume();
    expect(events).toContain("resume");
    session.stop();
    await tick();
    expect(asked).toHaveLength(2);
    expect(session.view.phase).toBe("idle");
  });

  it("reads the rest in the device voice and says why when ElevenLabs is out of credit", async () => {
    const synth = { speak: vi.fn(async (request: TtsRequest) => { if (request.seq === 1) throw new BrokerError("quota", "no credit", 402); return { audio: new Blob(["a"]), chars: 10 }; }) };
    const { session, ends, spoken, tick } = rig({ synth });
    session.start(TEXT, "page");
    await tick();
    ends.shift()!();
    await tick();
    await tick();
    expect(session.view).toMatchObject({ phase: "playing", voice: "device", used: 10 });
    expect(session.view.note).toBe("ElevenLabs credit is used up. Reading in this device's voice.");
    expect(spoken[0]).toContain("Five six");
  });

  it("uses the device voice from the first word where there is no ElevenLabs route", async () => {
    const { session, spoken } = rig({ synth: null });
    session.start("Hello there.", "page");
    expect(session.view).toMatchObject({ phase: "playing", voice: "device", used: 0 });
    expect(session.view.note).toContain("ElevenLabs is not available here.");
    expect(spoken).toEqual(["Hello there."]);
  });

  it("says so when no voice can read at all", async () => {
    const { session } = rig({ synth: null, device: null });
    session.start("Hello there.", "page");
    expect(session.view.phase).toBe("error");
    expect(session.view.note).toContain("no voice to read with");
  });

  it("is idle with a note for a page with no words", () => {
    const { session } = rig();
    session.start("   ", "page");
    expect(session.view).toMatchObject({ phase: "error", note: "There is nothing here to read aloud." });
  });

  it("settles start() when the voice begins, and rejects with the engine's code when it refuses", async () => {
    const ok = rig();
    const started = ok.session.start(TEXT, "page");
    await ok.tick();
    await expect(started).resolves.toBeUndefined();

    const refusing: Device = { available: () => true, speak: async () => { throw Object.assign(new Error("Another app holds the audio."), { code: "focus" }); }, stop: () => undefined };
    const refused = rig({ synth: null, device: refusing });
    await expect(refused.session.start("Hello there.", "voice")).rejects.toMatchObject({ code: "focus" });
    expect(refused.session.view).toMatchObject({ phase: "error", code: "focus" });
  });
});
