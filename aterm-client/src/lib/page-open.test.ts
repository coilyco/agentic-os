import { describe, expect, it, vi } from "vitest";
import { canShare, isLocalAddress, keptAddress, publishedAddress, sharePage } from "./page-open";

const PAGE = `pg_${"a".repeat(20)}`;
const DAEMON = "dmn_01HZX3KA4B8N";
const CLIENT = "https://client.example.test/aterm/";

describe("a published page's address", () => {
  it("is the page's own path under this client, the client's path kept", () => {
    expect(publishedAddress(PAGE, CLIENT)).toBe(`${CLIENT}p/${PAGE}`);
    expect(publishedAddress(PAGE, `${CLIENT}?code=spent#top`)).toBe(`${CLIENT}p/${PAGE}`);
    expect(publishedAddress(PAGE, "https://client.example.test")).toBe(`https://client.example.test/p/${PAGE}`);
  });

  it("is nothing where the build knows no client, or for what is not a page", () => {
    expect(publishedAddress(PAGE, null)).toBeNull();
    expect(publishedAddress("desk-1", CLIENT)).toBeNull();
  });
});

describe("a kept page's address", () => {
  it("takes the account route first, which renders and answers", () => {
    expect(keptAddress({ page: PAGE, accountDaemonId: DAEMON, hostAddress: "wss://box.example.test:7419/" }, CLIENT)).toBe(`${CLIENT}p/${PAGE}`);
  });

  it("is the hosting daemon's own address with no account for that machine", () => {
    expect(keptAddress({ page: PAGE, hostAddress: "wss://box.example.test:7419/" }, CLIENT)).toBe(`https://box.example.test:7419/p/${PAGE}`);
    expect(keptAddress({ page: PAGE, hostAddress: "ws://127.0.0.1:7419/" }, null)).toBe(`http://127.0.0.1:7419/p/${PAGE}`);
    expect(keptAddress({ page: PAGE, accountDaemonId: DAEMON, hostAddress: "wss://box.example.test/" }, null)).toBe(`https://box.example.test/p/${PAGE}`);
  });

  it("is nothing when there is no address to give", () => {
    expect(keptAddress({ page: PAGE }, CLIENT)).toBeNull();
    expect(keptAddress({ page: PAGE, hostAddress: "through the broker" }, CLIENT)).toBeNull();
  });

  it("knows an address only its own machine reaches", () => {
    expect(isLocalAddress(`http://127.0.0.1:7419/p/${PAGE}`)).toBe(true);
    expect(isLocalAddress(`${CLIENT}p/${PAGE}`)).toBe(false);
  });
});

const PHONE = "Mozilla/5.0 (Linux; Android 15)";

describe("sharing", () => {
  it("is offered on Android, by the app or by the browser's own sheet", () => {
    const invoke = vi.fn();
    expect(canShare({ invoke, agent: PHONE })).toBe(true);
    expect(canShare({ invoke: null, agent: PHONE, share: async () => {} })).toBe(true);
    expect(canShare({ invoke: null, agent: PHONE })).toBe(false);
    expect(canShare({ invoke, agent: "Mozilla/5.0 (Macintosh)" })).toBe(false);
  });

  it("asks the app's plugin, or the browser where there is no app", async () => {
    const invoke = vi.fn(async () => null);
    await sharePage(CLIENT, "Plan", { invoke, agent: PHONE });
    expect(invoke).toHaveBeenCalledWith("plugin:sharetarget|share", { url: CLIENT, title: "Plan" });
    const share = vi.fn(async () => {});
    await sharePage(CLIENT, "Plan", { invoke: null, agent: PHONE, share });
    expect(share).toHaveBeenCalledWith({ title: "Plan", url: CLIENT });
  });

  it("says nothing when the sheet is closed, and says so when it never opened", async () => {
    const closed = Object.assign(new Error("closed"), { name: "AbortError" });
    expect(await sharePage(CLIENT, "Plan", { invoke: null, agent: PHONE, share: () => Promise.reject(closed) })).toEqual({ ok: true });
    const old = () => Promise.reject("sharetarget.share not allowed");
    expect(await sharePage(CLIENT, "Plan", { invoke: old, agent: PHONE })).toEqual({ ok: false, message: "The share sheet did not open. The address is below to copy." });
  });
});
