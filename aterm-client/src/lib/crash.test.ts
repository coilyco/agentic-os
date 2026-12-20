import { beforeEach, describe, expect, it, vi } from "vitest";

const init = vi.fn();
const failure = { next: undefined as Error | undefined };
vi.mock("@sentry/svelte", () => ({
  browserTracingIntegration: () => ({ name: "BrowserTracing" }),
  init: (options: unknown) => {
    if (failure.next) throw failure.next;
    init(options);
  },
}));

const crash = await import("./crash");

describe("crash reporting", () => {
  beforeEach(() => init.mockReset());

  it("stays off without a DSN", () => {
    expect(crash.initCrashReporting("")).toBe(false);
    expect(crash.initCrashReporting(undefined)).toBe(false);
    expect(init).not.toHaveBeenCalled();
  });

  it("keeps default integrations, adds tracing, and no replay or console capture", () => {
    expect(crash.initCrashReporting("https://public@example.invalid/1")).toBe(true);
    const options = init.mock.calls[0]?.[0];
    expect(options.sendDefaultPii).toBe(false);
    expect(options.tracesSampleRate).toBe(1);
    expect(options.integrations).toEqual([{ name: "BrowserTracing" }]);
  });

  it("logs only the error name when init fails", () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    failure.next = new TypeError("https://secret-key@o0.ingest.example/1");
    expect(crash.initCrashReporting("https://secret-key@o0.ingest.example/1")).toBe(false);
    expect(String(warn.mock.calls[0]?.[0])).toContain("TypeError");
    expect(String(warn.mock.calls[0]?.[0])).not.toContain("secret-key");
    failure.next = undefined;
  });

  it("scrubs terminal traffic and keeps the exception readable", () => {
    const secret = ["TERMINAL", "SECRET"].join("-");
    const event = crash.beforeSend({
      type: undefined,
      exception: { values: [{ type: "TypeError", value: "pane crashed" }] },
      extra: { session: { input: secret, seat: "eng-platform" } },
      breadcrumbs: [{ category: "ws", data: { payload: secret, kind: "frame" } }],
    });
    expect(event?.exception?.values?.[0]?.value).toBe("pane crashed");
    expect(JSON.stringify(event)).not.toContain(secret);
    expect(JSON.stringify(event)).toContain("eng-platform");
  });

  it("drops the host from a fetch breadcrumb to a tailnet host and keeps path and method", () => {
    const crumb = crash.beforeBreadcrumb({
      category: "fetch",
      type: "http",
      data: { url: "https://tower.example.ts.net:7419/api/sessions?limit=5", method: "POST", status_code: 200 },
    });
    expect(crumb.data).toEqual({ url: "https://[host]/api/sessions?limit=5", method: "POST", status_code: 200 });
    expect(JSON.stringify(crumb)).not.toMatch(/tower|example\.ts\.net|7419/);
  });

  it("is wired into Sentry for breadcrumbs and events", () => {
    crash.initCrashReporting("https://public@example.invalid/1");
    const options = init.mock.calls[0]?.[0];
    const crumb = options.beforeBreadcrumb({ category: "fetch", data: { url: "http://tower.example.ts.net/x" } });
    expect(crumb.data.url).toBe("http://[host]/x");
    expect(options.beforeSend).toBe(crash.beforeSend);
  });

  it("drops every host from an event: request, headers, exception, frames, navigation and extra", () => {
    const names = /tower|ghost|example\.ts\.net|100\.64\.0\.7|fd00::7|operator|7419/;
    const event = crash.beforeSend({
      type: undefined,
      request: {
        url: "https://tower.example.ts.net/#/hosts",
        headers: { Referer: "https://tower.example.ts.net:7419/app/", "User-Agent": "test" },
      },
      exception: {
        values: [
          {
            type: "TypeError",
            value: "WebSocket to wss://operator@ghost.example.ts.net:7419/ws failed",
            stacktrace: {
              frames: [{ filename: "https://100.64.0.7:7419/assets/app.js", abs_path: "https://100.64.0.7:7419/assets/app.js" }],
            },
          },
        ],
      },
      breadcrumbs: [
        { category: "navigation", data: { from: "https://tower.example.ts.net/a", to: "https://tower.example.ts.net/b" } },
        { category: "fetch", data: { url: "wss://[fd00::7]:7419/ws", method: "GET" } },
      ],
      extra: { address: "https://ghost.example.ts.net:7419/health" },
    });
    expect(JSON.stringify(event)).not.toMatch(names);
    expect(event?.request?.url).toBe("https://[host]/#/hosts");
    expect(event?.exception?.values?.[0]?.stacktrace?.frames?.[0]?.abs_path).toBe("https://[host]/assets/app.js");
    expect(event?.breadcrumbs?.[1]?.data).toEqual({ url: "wss://[host]/ws", method: "GET" });
    expect(event?.breadcrumbs?.[0]?.data).toEqual({ from: "https://[host]/a", to: "https://[host]/b" });
  });

  it("leaves text that holds no url alone", () => {
    expect(crash.scrubUrl("pane crashed at /api/sessions: no host here")).toBe("pane crashed at /api/sessions: no host here");
  });

  it("keeps a signed page link's signature out of events and traces", () => {
    const signature = "a".repeat(20) + "-_" + "B".repeat(21);
    const link = `https://pages.example/s/1797784592/${signature}/pg_abcdefghijklmnopqrst/index.html`;
    const data = { "url.full": link };
    const trace = crash.beforeSendTransaction({
      type: "transaction",
      spans: [{ span_id: "1", trace_id: "2", start_timestamp: 0, description: link, data }],
      contexts: { trace: { span_id: "1", trace_id: "2", data: { ...data } } },
    });
    const event = crash.beforeSend({ type: undefined, message: `failed to load ${link}` });
    expect(JSON.stringify([trace, event])).not.toContain(signature);
    expect(trace.spans?.[0]?.description).toBe(
      "https://[host]/s/1797784592/[Filtered]/pg_abcdefghijklmnopqrst/index.html",
    );
  });

  it("drops a value nested past the depth cap instead of letting a host through", () => {
    let deep: unknown = { url: "https://tower.example.ts.net/x" };
    for (let i = 0; i < 40; i++) deep = { next: deep };
    expect(JSON.stringify(crash.scrubUrls(deep))).not.toContain("tower");
  });

  it("sends every crash, with no per-minute cap", () => {
    const sent = Array.from({ length: 60 }, () => crash.beforeSend({ type: undefined }));
    expect(sent.filter(Boolean)).toHaveLength(60);
  });
});

describe("an installed app's reports", () => {
  beforeEach(() => init.mockReset());

  it("carry no traces", () => {
    expect(crash.initCrashReporting("https://public@example.invalid/1", { inApp: true })).toBe(true);
    const options = init.mock.calls[0]?.[0];
    expect(options.tracesSampleRate).toBe(0);
    expect(options.integrations).toEqual([]);
  });

  it("lose home folder names, the sign-in code, hosts and page signatures", () => {
    for (const path of ["C:\\Users\\Jane Doe\\AppData\\x", "C:\\\\Users\\\\Jane Doe\\\\x", "/Users/jane/x", "at /home/jane/x"]) {
      expect(crash.scrubAppText(path)).not.toMatch(/jane|doe/i);
      expect(crash.scrubAppText(path)).toContain("[Filtered]");
    }
    expect(crash.scrubAppText("opened dev.coilyco.treehouse:/signin?code=abc123 now")).toBe("opened dev.coilyco.treehouse:/signin now");
    expect(crash.scrubAppText("GET https://box.tail1234.ts.net/home/list?token=abc")).toBe("GET https://[host]/home/list");
    expect(crash.scrubAppText(`see https://pages.example/s/12/${"a".repeat(43)}`)).toBe("see https://[host]/s/12/[Filtered]");
    expect(crash.scrubAppText("panicked at src\\win.rs:12:5: boom")).toBe("panicked at src\\win.rs:12:5: boom");
  });
});
