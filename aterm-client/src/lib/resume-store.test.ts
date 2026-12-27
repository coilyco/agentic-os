import { describe, expect, it, vi } from "vitest";
import { nativeProofStore } from "./resume-store";

/** The plugin's resume slot as the page sees it: one string, or nothing. */
function plugin(first: string | null = null, refuse: string[] = []) {
  const slot = { value: first };
  const calls: string[] = [];
  const invoke = vi.fn(async (command: string, args?: unknown) => {
    const name = command.replace("plugin:devicekey|", "");
    calls.push(name);
    if (refuse.includes(name)) throw new Error("unknown command");
    if (name === "resume_read") return { value: slot.value };
    if (name === "resume_write") return void (slot.value = (args as { value: string }).value);
    if (name === "resume_clear") return void (slot.value = null);
    throw new Error(`unexpected ${name}`);
  });
  return { slot, calls, core: { invoke } };
}

describe("the resume proof store", () => {
  it("keeps one proof per host in the one slot", async () => {
    const { slot, core } = plugin();
    const store = nativeProofStore(core);
    await store.write("ws://a", "P1");
    await store.write("ws://b", "P2");
    expect(JSON.parse(slot.value!)).toEqual({ "ws://a": "P1", "ws://b": "P2" });
    expect(await store.read("ws://a")).toBe("P1");
    expect(await store.read("ws://c")).toBeNull();
  });

  it("clears the slot itself once the last proof goes", async () => {
    const { slot, calls, core } = plugin();
    const store = nativeProofStore(core);
    await store.write("ws://a", "P1");
    await store.clear("ws://a");
    expect(slot.value).toBeNull();
    expect(calls.at(-1)).toBe("resume_clear");
  });

  it("runs changes in order, so two hosts unlocking together keep both", async () => {
    const { slot, core } = plugin();
    const store = nativeProofStore(core);
    await Promise.all([store.write("ws://a", "P1"), store.write("ws://b", "P2"), store.clear("ws://a")]);
    expect(JSON.parse(slot.value!)).toEqual({ "ws://b": "P2" });
  });

  it("reads a slot that is not a map of strings as empty", async () => {
    for (const text of ["", "nope", "[1]", "null", JSON.stringify({ "ws://a": 4, "ws://b": "" })]) {
      expect(await nativeProofStore(plugin(text).core).read("ws://a")).toBeNull();
    }
  });

  it("answers empty and never throws when the shell has no resume commands", async () => {
    const { calls, core } = plugin(null, ["resume_read", "resume_write", "resume_clear"]);
    const store = nativeProofStore(core);
    await expect(store.write("ws://a", "P1")).resolves.toBeUndefined();
    await expect(store.read("ws://a")).resolves.toBeNull();
    await expect(store.clear("ws://a")).resolves.toBeUndefined();
    expect(calls.every((call) => call.startsWith("resume_"))).toBe(true);
  });

  it("never touches the kept sign-in's commands", async () => {
    const { calls, core } = plugin("{}");
    const store = nativeProofStore(core);
    await store.write("ws://a", "P1");
    await store.clear("ws://a");
    expect(calls.some((call) => call.startsWith("session_"))).toBe(false);
  });
});
