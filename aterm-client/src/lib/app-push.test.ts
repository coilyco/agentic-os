import { beforeEach, describe, expect, it, vi } from "vitest";
import { BrokerClient, BrokerError } from "./broker";
import { DENIED, dueForRegistration, disableAppPush, enableAppPush, NOT_IN_THIS_APP, NOT_SET_UP, parseTap, refusal, reRegister, reRegisterRefusal, RETRY_WAITS_MS, SIGNED_OUT, STILL_FAILING, takeTap, type AppRegistrar } from "./app-push";

// The push plugin as the page sees it. `permission` is the notification plugin's answer.
function plugin(options: { permission?: boolean | null; allow?: boolean; register?: unknown; token?: string | null; tap?: unknown } = {}) {
  const calls: string[] = [];
  const core = {
    invoke: vi.fn(async (command: string) => {
      calls.push(command);
      if (command === "plugin:notification|is_permission_granted") return "permission" in options ? options.permission : true;
      if (command === "plugin:notification|request_permission") return options.allow === false ? "denied" : "granted";
      if (command === "plugin:push|register") {
        if (options.register instanceof Error) throw options.register;
        return options.register ?? { token: "tok:1", device: "Pixel 8" };
      }
      if (command === "plugin:push|token") return options.token === undefined ? "tok:1" : options.token;
      if (command === "plugin:push|take_tap") return options.tap ?? null;
      throw new Error(`unexpected ${command}`);
    }),
  };
  return { core, calls };
}

const registrar = () => {
  const seen: { register: [string, string][]; versions: (string | undefined)[]; unregister: string[] } = { register: [], versions: [], unregister: [] };
  const target: AppRegistrar = {
    register: async (token, device, version) => void (seen.register.push([token, device]), seen.versions.push(version)),
    unregister: async (token) => void seen.unregister.push(token),
  };
  return { target, seen };
};

const rejection = (code: string) => Object.assign(new Error(code), { code });

beforeEach(() => {
  globalThis.localStorage?.clear?.();
});

describe("turning it on", () => {
  it("refuses with the phone's settings named when notifications are denied, and registers nothing", async () => {
    const { core, calls } = plugin({ permission: false });
    const { target, seen } = registrar();
    await expect(enableAppPush(core, target)).rejects.toThrow(DENIED);
    expect(seen.register).toEqual([]);
    expect(calls).not.toContain("plugin:push|register");
  });

  it("asks once when never asked, and a no is the same refusal", async () => {
    const { core, calls } = plugin({ permission: null, allow: false });
    const { target } = registrar();
    await expect(enableAppPush(core, target)).rejects.toThrow(DENIED);
    expect(calls).toContain("plugin:notification|request_permission");
  });

  it("sends the plugin's token and device to the broker", async () => {
    const { core } = plugin({ permission: null });
    const { target, seen } = registrar();
    await enableAppPush(core, target);
    expect(seen.register).toEqual([["tok:1", "Pixel 8"]]);
  });

  it("sends the installed build's version, and none when the plugin gives none or an unreadable one", async () => {
    const { target, seen } = registrar();
    await enableAppPush(plugin({ register: { token: "tok:1", device: "Pixel 8", version: "0.74.0" } }).core, target);
    await enableAppPush(plugin({ register: { token: "tok:2", device: "Pixel 8" } }).core, target);
    await enableAppPush(plugin({ register: { token: "tok:3", device: "Pixel 8", version: "not a version\n" } }).core, target);
    await enableAppPush(plugin({ register: { token: "tok:4", device: "Pixel 8", version: "9".repeat(33) } }).core, target);
    expect(seen.versions).toEqual(["0.74.0", undefined, undefined, undefined]);
  });

  it("names the device even when the plugin gives none, within the broker's 64", async () => {
    const { target, seen } = registrar();
    await enableAppPush(plugin({ register: { token: "tok:2", device: "" } }).core, target);
    await enableAppPush(plugin({ register: { token: "tok:3", device: "x".repeat(80) } }).core, target);
    expect(seen.register.map(([, device]) => device)).toEqual(["Android", "x".repeat(64)]);
  });

  it("passes a plugin refusal on for the switch to word", async () => {
    const { target, seen } = registrar();
    await expect(enableAppPush(plugin({ register: rejection("push_off") }).core, target)).rejects.toMatchObject({ code: "push_off" });
    await expect(enableAppPush(plugin({ register: { token: "" } }).core, target)).rejects.toMatchObject({ code: "no_token" });
    expect(seen.register).toEqual([]);
  });
});

describe("turning it off", () => {
  it("drops this phone's token at the broker", async () => {
    const { target, seen } = registrar();
    await disableAppPush(plugin().core, target);
    expect(seen.unregister).toEqual(["tok:1"]);
  });

  it("sends nothing when no token was ever made", async () => {
    const { target, seen } = registrar();
    await disableAppPush(plugin({ token: null }).core, target);
    expect(seen.unregister).toEqual([]);
  });
});

describe("each sign-in", () => {
  const noWait = async () => {};

  it("registers the token again without asking", async () => {
    const { target, seen } = registrar();
    expect(await reRegister(plugin({ permission: null }).core, target, { wait: noWait })).toEqual({ ok: true });
    expect(seen.register).toHaveLength(1);
  });

  it("hands a refusal back instead of swallowing it, and does not retry one that needs a person", async () => {
    const { target } = registrar();
    const waits: number[] = [];
    const result = await reRegister(plugin({ register: rejection("push_off") }).core, target, { wait: async (ms) => void waits.push(ms) });
    expect(result).toMatchObject({ ok: false, error: { code: "push_off" } });
    const signedOut = { ...target, register: async () => Promise.reject(new BrokerError("unauthorized", "Sign in.", 401)) };
    expect(await reRegister(plugin().core, signedOut, { wait: async (ms) => void waits.push(ms) })).toMatchObject({ ok: false });
    expect(waits).toEqual([]);
  });

  it("retries a broker that could not be reached, and stops once one lands", async () => {
    const waits: number[] = [];
    let calls = 0;
    const flaky: AppRegistrar = {
      register: async () => {
        if (++calls < 3) throw new BrokerError("network", "The broker could not be reached.", 0);
      },
      unregister: async () => {},
    };
    expect(await reRegister(plugin().core, flaky, { wait: async (ms) => void waits.push(ms) })).toEqual({ ok: true });
    expect(calls).toBe(3);
    expect(waits).toEqual(RETRY_WAITS_MS.slice(0, 2));
  });

  it("gives up after the last wait with the last refusal", async () => {
    const waits: number[] = [];
    let calls = 0;
    const down: AppRegistrar = { register: async () => {
      calls++;
      throw new BrokerError("bad_request", "The broker is down.", 503);
    }, unregister: async () => {} };
    const result = await reRegister(plugin().core, down, { wait: async (ms) => void waits.push(ms) });
    expect(result).toMatchObject({ ok: false, error: { status: 503 } });
    expect(calls).toBe(RETRY_WAITS_MS.length + 1);
    expect(waits).toEqual(RETRY_WAITS_MS);
  });

  it("stops retrying once the person signed out or switched it off", async () => {
    let calls = 0;
    const down: AppRegistrar = {
      register: async () => {
        calls++;
        throw new BrokerError("network", "The broker could not be reached.", 0);
      },
      unregister: async () => {},
    };
    const result = await reRegister(plugin().core, down, { wait: noWait, proceed: () => false });
    expect(result.ok).toBe(false);
    expect(calls).toBe(1);
  });

  it("retries a push service that gave no token, since the network may not be up yet", async () => {
    const { target, seen } = registrar();
    const core = plugin({ register: { token: "" } }).core;
    const result = await reRegister(core, target, { wait: noWait });
    expect(result).toMatchObject({ ok: false, error: { code: "no_token" } });
    expect(core.invoke).toHaveBeenCalledTimes(RETRY_WAITS_MS.length + 1);
    expect(seen.register).toEqual([]);
  });

  it("words a failure with no words of its own as still failing", () => {
    expect(reRegisterRefusal(new Error("boom"), true)).toBe(STILL_FAILING);
    expect(reRegisterRefusal(rejection("push_off"), true)).toBe(NOT_SET_UP);
    expect(reRegisterRefusal(new BrokerError("network", "The broker could not be reached.", 0), true)).toBe("The broker could not be reached.");
  });
});

describe("what the switch says", () => {
  it("says plainly that a phone build without the server's push is not set up, and a Mac cannot", () => {
    expect(refusal(rejection("push_off"), true)).toBe(NOT_SET_UP);
    expect(refusal(rejection("push_off"), false)).toBe(NOT_IN_THIS_APP);
    expect(NOT_SET_UP).toMatch(/not set up on this server.*while the app is open still work/);
    // A broker with no FCM credential, once COI-3777 has it refuse that way.
    expect(refusal(new BrokerError("push_off", "Notifications with the app closed are not set up on this server.", 503), true)).toBe(NOT_SET_UP);
  });

  it("asks for a sign-in when the session is gone, and passes the broker's own words on", () => {
    expect(refusal(new BrokerError("unauthorized", "token expired", 401), true)).toBe(SIGNED_OUT);
    expect(refusal(new BrokerError("forbidden", "registering an app needs a user-verified session", 403), true)).toBe("registering an app needs a user-verified session");
    expect(refusal(new BrokerError("network", "The broker could not be reached.", 0), true)).toBe("The broker could not be reached.");
  });

  it("never shows a raw exception", () => {
    expect(refusal(new TypeError("x is undefined"), true)).toBe("Notifications with the app closed could not be turned on. Try again.");
    expect(refusal(rejection("no_token"), true)).toMatch(/gave no token/);
  });
});

describe("a tapped push", () => {
  it("reads a seat tap and a machine tap, and drops anything else", () => {
    expect(parseTap({ kind: "ask", daemon_id: "d1", session: "eng-platform-tender-beetle", tag: "t" })).toEqual({ kind: "ask", daemonId: "d1", session: "eng-platform-tender-beetle", tag: "t" });
    expect(parseTap({ kind: "reachable", daemon_id: "d1", session: null, tag: "t" })).toEqual({ kind: "reachable", daemonId: "d1", session: null, tag: "t" });
    expect(parseTap({ kind: "ask", session: "s" })).toBeNull();
    // An approval's button carries its choice. Anything else is no choice.
    expect(parseTap({ kind: "approval", daemon_id: "d1", session: null, tag: "treehouse-approval-ap1", choice: "approve" })).toEqual({ kind: "approval", daemonId: "d1", session: null, tag: "treehouse-approval-ap1", choice: "approve" });
    expect(parseTap({ kind: "approval", daemon_id: "d1", session: null, tag: "treehouse-approval-ap1", choice: "maybe" })).not.toHaveProperty("choice");
    expect(parseTap({ kind: "notify", daemon_id: "d1", session: "s", tag: "t", page: "pg_abcdefghijklmnopqrst" })).toMatchObject({ page: "pg_abcdefghijklmnopqrst" });
    expect(parseTap({ kind: "notify", daemon_id: "d1", session: "s", tag: "t", page: null })).not.toHaveProperty("page");
    expect(parseTap(null)).toBeNull();
  });

  it("reads a note's tap as a machine tap, whatever seat the push names (COI-5213)", () => {
    expect(parseTap({ kind: "note", daemon_id: "d1", session: "eng-platform-beetle-ox", tag: "treehouse-note-abc12345" })).toEqual({ kind: "note", daemonId: "d1", session: null, tag: "treehouse-note-abc12345" });
    expect(parseTap({ kind: "ask", daemon_id: "d1", session: "eng-platform-beetle-ox" })).toMatchObject({ session: "eng-platform-beetle-ox" });
  });

  it("takes the launch tap once, and a failing plugin reads as no tap", async () => {
    expect(await takeTap(plugin({ tap: { kind: "prompt", daemon_id: "d2", session: "s", tag: "t" } }).core)).toMatchObject({ daemonId: "d2", session: "s" });
    expect(await takeTap({ invoke: async () => Promise.reject(new Error("no plugin")) })).toBeNull();
  });

  it("takes a cold-start page tap and approval tap with their page and choice (COI-5227)", async () => {
    // The shape `take_tap` returns: the Rust Tap serialised, nulls included.
    const page = { kind: "notify", daemon_id: "d1", session: null, tag: "treehouse-page-1", page: "pg_abcdefghijklmnopqrst", choice: null };
    const approval = { kind: "approval", daemon_id: "d1", session: "s", tag: "treehouse-approval-ap1", page: null, choice: "approve" };
    expect(await takeTap(plugin({ tap: page }).core)).toEqual({ kind: "notify", daemonId: "d1", session: null, tag: "treehouse-page-1", page: "pg_abcdefghijklmnopqrst" });
    expect(await takeTap(plugin({ tap: approval }).core)).toEqual({ kind: "approval", daemonId: "d1", session: "s", tag: "treehouse-approval-ap1", choice: "approve" });
  });
});

describe("the broker's shapes", () => {
  it("registers as app-register.v1 and unregisters as app-unregister.v1, with the account's token", async () => {
    const sent: { url: string; method: string; auth: string; body: unknown }[] = [];
    const fetch = vi.fn(async (url: string, init: RequestInit) => {
      sent.push({ url, method: init.method!, auth: (init.headers as Record<string, string>).Authorization ?? "", body: JSON.parse(String(init.body)) });
      return new Response(null, { status: 204 });
    });
    const broker = new BrokerClient({ baseUrl: "https://broker.example/", accessToken: async () => "acc", fetch: fetch as unknown as typeof globalThis.fetch });
    await broker.registerApp("tok:1", "Pixel 8");
    await broker.registerApp("tok:1", "Pixel 8", "0.74.0");
    await broker.unregisterApp("tok:1");
    expect(sent).toEqual([
      { url: "https://broker.example/v1/push/apps", method: "POST", auth: "Bearer acc", body: { platform: "android", token: "tok:1", device: "Pixel 8" } },
      { url: "https://broker.example/v1/push/apps", method: "POST", auth: "Bearer acc", body: { platform: "android", token: "tok:1", device: "Pixel 8", version: "0.74.0" } },
      { url: "https://broker.example/v1/push/apps/unregister", method: "POST", auth: "Bearer acc", body: { token: "tok:1" } },
    ]);
  });
});

describe("the token put back at the broker (COI-6377)", () => {
  const TEN_MINUTES = 10 * 60 * 1000;
  it("is due when nothing was sent, and again once ten minutes have passed since the last success", () => {
    expect(dueForRegistration(null, 1_000)).toBe(true);
    expect(dueForRegistration(1_000, 1_000 + TEN_MINUTES - 1)).toBe(false);
    expect(dueForRegistration(1_000, 1_000 + TEN_MINUTES)).toBe(true);
  });
});
