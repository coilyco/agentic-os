import { describe, expect, it, vi } from "vitest";
import { BrokerClient, BrokerError } from "./broker";

const client = (answer: (url: string, init?: RequestInit) => Response | Promise<Response>) => {
  const fetch = vi.fn(async (url: RequestInfo | URL, init?: RequestInit) => answer(String(url), init));
  return { fetch, broker: new BrokerClient({ baseUrl: "https://broker.example/", accessToken: async () => "tok", fetch: fetch as unknown as typeof globalThis.fetch }) };
};

describe("the broker's read-aloud route", () => {
  it("asks whether it exists without sending any text, and reads a refusal as no", async () => {
    const yes = client(() => Response.json({ available: true, max_chars: 3000 }));
    expect(await yes.broker.ttsAvailable()).toEqual({ available: true, maxChars: 3000 });
    expect(yes.fetch).toHaveBeenCalledWith("https://broker.example/v1/tts", expect.objectContaining({ method: "GET" }));
    expect((yes.fetch.mock.calls[0]![1] as RequestInit).body).toBeUndefined();
    expect(await client(() => new Response("{}", { status: 404 })).broker.ttsAvailable()).toEqual({ available: false, maxChars: 0 });
    expect(await client(() => Response.json({ available: false })).broker.ttsAvailable()).toMatchObject({ available: false });
  });

  it("sends one piece with its read id and answers the audio and the characters billed", async () => {
    const { broker, fetch } = client(() => new Response(new Blob(["mp3"]), { headers: { "Content-Type": "audio/mpeg", "X-TTS-Chars": "42" } }));
    const reply = await broker.speak({ text: "Hello.", read_id: "r1", seq: 0, source: "page" });
    expect(reply.chars).toBe(42);
    expect(await reply.audio.text()).toBe("mp3");
    const init = fetch.mock.calls[0]![1] as RequestInit;
    expect(init.method).toBe("POST");
    expect(JSON.parse(String(init.body))).toEqual({ text: "Hello.", read_id: "r1", seq: 0, source: "page" });
    expect((init.headers as Record<string, string>).Authorization).toBe("Bearer tok");
  });

  it.each([
    [402, "quota"],
    [403, "passkey_required"],
    [413, "too_long"],
    [409, "bad_read"],
    [503, "unavailable"],
  ])("names a %i as %s", async (status, code) => {
    const { broker } = client(() => Response.json({ error: code, message: "no" }, { status }));
    await expect(broker.speak({ text: "x", read_id: "r", seq: 0, source: "page" })).rejects.toMatchObject({ code, status });
  });

  it("carries how long to wait on a 429, and reads a proxy's page as unavailable", async () => {
    const limited = client(() => Response.json({ error: "rate_limited", message: "slow" }, { status: 429, headers: { "Retry-After": "7" } }));
    await expect(limited.broker.speak({ text: "x", read_id: "r", seq: 0, source: "reply" })).rejects.toMatchObject({ code: "rate_limited", retryAfter: 7 });
    const proxy = client(() => new Response("<html>bad gateway</html>", { status: 502 }));
    await expect(proxy.broker.speak({ text: "x", read_id: "r", seq: 0, source: "voice" })).rejects.toBeInstanceOf(BrokerError);
    await expect(proxy.broker.speak({ text: "x", read_id: "r", seq: 0, source: "voice" })).rejects.toMatchObject({ code: "unavailable" });
  });
});
