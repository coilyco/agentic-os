import { describe, expect, it } from "vitest";
import { nativeSpeaker, speakable } from "./read-aloud";

describe("speakable", () => {
  it("keeps a reply's words and drops its markup", () => {
    expect(speakable("## Done\n\nI ran `just test` and **all** passed, see [the run](https://example.test/r/1).\n- one\n- two")).toBe("Done I ran just test and all passed, see the run. one two");
  });

  it("names a code block instead of reading it", () => {
    expect(speakable("Try this:\n```sh\nrm -rf x\n```\nThen stop.")).toBe("Try this: code omitted. Then stop.");
  });
});

describe("nativeSpeaker", () => {
  it("reads the plugin's answers, and a failed call as no engine and idle", async () => {
    const calls: string[] = [];
    const ok = nativeSpeaker({ invoke: async (command) => (calls.push(command), command.endsWith("available") ? { available: true } : { phase: "speaking" }) });
    expect(await ok.available()).toBe(true);
    expect(await ok.phase()).toBe("speaking");
    const broken = nativeSpeaker({ invoke: async () => { throw new Error("no plugin"); } });
    expect(await broken.available()).toBe(false);
    expect(await broken.phase()).toBe("idle");
    await broken.stop();
  });
});
