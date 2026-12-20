import { render } from "svelte/server";
import { describe, expect, it, vi } from "vitest";
import { PAGE_SANDBOX, PagesClient, PagesError, VIEW_REUSE_MS } from "./treehouse-pages";

// The list.v1 and view.v1 examples from treehouse-servers contract/.
const LIST = { pages: [{ page: "pg_abcdefghijklmnopqrst", title: "Pick a launch date", files: 3, bytes: 48211, created: "2026-11-26T02:00:00Z", updated: "2026-11-26T02:05:00Z" }] };
const VIEW = { page: "pg_abcdefghijklmnopqrst", url: "https://pages.example/s/1793828100/NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs/pg_abcdefghijklmnopqrst/index.html", expires: 1793828100 };
const PAGE = VIEW.page as string;
const NOW = VIEW.expires * 1000 - 15 * 60_000;

vi.mock("./app.svelte", () => ({
  app: { hostedPages: { open: { page: "pg_abcdefghijklmnopqrst", title: "Pick a launch date", url: "https://pages.example/s/1/sig/pg_abcdefghijklmnopqrst/index.html", expires: 1, load: 1 }, opening: "", openError: "" } },
  closeHostedPage: () => {},
  openHostedPage: () => {},
  publishedPageAddress: () => null,
}));

function fake(answers: Array<{ status: number; body?: unknown; text?: string } | Error>) {
  const calls: { method: string; path: string; auth: string }[] = [];
  const fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    calls.push({ method: init?.method ?? "GET", path: new URL(String(input)).pathname, auth: new Headers(init?.headers).get("Authorization") ?? "" });
    const next = answers.shift();
    if (!next) throw new Error("no answer scripted");
    if (next instanceof Error) throw next;
    return new Response(next.text ?? JSON.stringify(next.body ?? {}), { status: next.status });
  });
  return { fetch: fetch as unknown as typeof globalThis.fetch, calls };
}

function client(answers: Parameters<typeof fake>[0], now = () => NOW) {
  const server = fake(answers);
  const tokens: boolean[] = [];
  const pages = new PagesClient({
    baseUrl: "https://pages-api.example/",
    fetch: server.fetch,
    now,
    readToken: async (fresh) => {
      tokens.push(fresh);
      return fresh ? "read-2" : "read-1";
    },
  });
  return { pages, calls: server.calls, tokens };
}

describe("PagesClient", () => {
  it("lists with a read token", async () => {
    const { pages, calls } = client([{ status: 200, body: LIST }]);
    expect(await pages.list()).toEqual(LIST.pages);
    expect(calls).toEqual([{ method: "GET", path: "/v1/pages", auth: "Bearer read-1" }]);
  });

  it("reuses a view URL while it has more than a minute left", async () => {
    let now = NOW;
    const { pages, calls } = client([{ status: 200, body: VIEW }, { status: 200, body: { ...VIEW, expires: VIEW.expires + 900 } }], () => now);
    await pages.view(PAGE);
    now = VIEW.expires * 1000 - VIEW_REUSE_MS - 1;
    expect((await pages.view(PAGE)).expires).toBe(VIEW.expires);
    expect(calls).toHaveLength(1);
  });

  it("asks again for a URL that has lapsed, or is about to", async () => {
    let now = NOW;
    const { pages, calls } = client([{ status: 200, body: VIEW }, { status: 200, body: { ...VIEW, expires: VIEW.expires + 900 } }], () => now);
    await pages.view(PAGE);
    now = VIEW.expires * 1000 - VIEW_REUSE_MS;
    expect((await pages.view(PAGE)).expires).toBe(VIEW.expires + 900);
    expect(calls.map((call) => `${call.method} ${call.path}`)).toEqual([`POST /v1/pages/${PAGE}/view`, `POST /v1/pages/${PAGE}/view`]);
  });

  it("asks again on a reload, however long the URL has left", async () => {
    const { pages, calls } = client([{ status: 200, body: VIEW }, { status: 200, body: VIEW }]);
    await pages.view(PAGE);
    await pages.view(PAGE, { fresh: true });
    expect(calls).toHaveLength(2);
  });

  it("forgets every URL on sign-out", async () => {
    const { pages, calls } = client([{ status: 200, body: VIEW }, { status: 200, body: VIEW }]);
    await pages.view(PAGE);
    pages.forget();
    await pages.view(PAGE);
    expect(calls).toHaveLength(2);
  });

  it("retries a refused token once with a fresh one", async () => {
    const { pages, calls, tokens } = client([{ status: 401, body: { error: "unauthorized", message: "token expired" } }, { status: 200, body: LIST }]);
    await pages.list();
    expect(tokens).toEqual([false, true]);
    expect(calls.map((call) => call.auth)).toEqual(["Bearer read-1", "Bearer read-2"]);
  });

  it("does not retry another account's page, which reads as missing", async () => {
    const { pages, calls } = client([{ status: 404, body: { error: "not_found", message: "no such page" } }]);
    await expect(pages.view(PAGE)).rejects.toMatchObject({ code: "not_found", status: 404 });
    expect(calls).toHaveLength(1);
  });

  it("names a network failure, and an error page that is not JSON", async () => {
    await expect(client([new TypeError("offline")]).pages.list()).rejects.toMatchObject({ code: "network", status: 0 });
    const proxy = client([{ status: 502, text: "<html>bad gateway</html>" }]).pages.list();
    await expect(proxy).rejects.toBeInstanceOf(PagesError);
    await expect(proxy).rejects.toMatchObject({ status: 502 });
  });
});

describe("the page frame", () => {
  it("runs scripts and nothing else: no same-origin, no referrer", async () => {
    expect(PAGE_SANDBOX).toBe("allow-scripts allow-forms");
    const { default: HostedPageReader } = await import("../components/HostedPageReader.svelte");
    const { body } = render(HostedPageReader);
    const frames = body.match(/<iframe[^>]*>/g) ?? [];
    expect(frames).toHaveLength(1);
    expect(frames[0]).toMatch(/\ssandbox="allow-scripts allow-forms"/);
    expect(frames[0]).toMatch(/\sreferrerpolicy="no-referrer"/);
    expect(frames[0]).not.toMatch(/allow-same-origin/);
  });

});
