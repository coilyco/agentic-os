import { describe, expect, it, vi } from "vitest";

const envelopes: unknown[] = [];

// The real SDK, with the network swapped for a list.
vi.mock("@sentry/svelte", async (importOriginal) => {
  const real = await importOriginal<typeof import("@sentry/svelte")>();
  return {
    ...real,
    init: (options: Parameters<typeof real.init>[0]) =>
      real.init({
        ...options,
        transport: () => ({
          send: async (envelope: unknown) => {
            envelopes.push(envelope);
            return {};
          },
          flush: async () => true,
        }),
      }),
  };
});

window.fetch = async () => new Response("ok");
const Sentry = await import("@sentry/svelte");
const { initCrashReporting } = await import("./crash");

describe("a traced page load", () => {
  it("names no daemon host and carries no query or terminal data", async () => {
    window.history.replaceState(null, "", "/?q=page-marker");
    initCrashReporting("https://public@example.invalid/1");
    Sentry.getActiveSpan()?.end();
    await Sentry.flush(2000);
    envelopes.length = 0;

    await Sentry.startSpan({ name: "load", op: "pageload", forceTransaction: true }, async () => {
      await fetch("https://tower-marker.example.ts.net:7419/api/sessions?q=query-marker");
      Sentry.startSpan({ name: "frame", attributes: { input: "typed-marker" } }, () => {});
    });
    await new Promise((resolve) => setTimeout(resolve, 50));
    await Sentry.flush(2000);

    const traces = (envelopes as [unknown, [{ type: string }, { spans: { op?: string }[] }][]][])
      .flatMap(([, items]) => items)
      .filter(([header]) => header.type === "transaction")
      .map(([, body]) => body);
    expect(traces).toHaveLength(1);
    expect(traces[0]!.spans.map((span) => span.op)).toContain("http.client");
    const dump = JSON.stringify(traces);
    expect(dump).not.toMatch(/tower-marker|example\.ts\.net|7419/);
    expect(dump).not.toMatch(/(page|query|typed)-marker/);
    expect(dump).toContain("https://[host]/api/sessions");
  });
});
