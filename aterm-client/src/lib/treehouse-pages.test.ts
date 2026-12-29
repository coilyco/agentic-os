import { render } from "svelte/server";
import { describe, expect, it, vi } from "vitest";
import { PAGE_SANDBOX, PagesClient, PagesError, type PagesOptions, VIEW_REUSE_MS } from "./treehouse-pages";

// The list.v1 and view.v1 examples from treehouse-servers contract/.
const LIST = { pages: [{ page: "pg_abcdefghijklmnopqrst", title: "Pick a launch date", files: 3, bytes: 48211, created: "2026-11-26T02:00:00Z", updated: "2026-11-26T02:05:00Z" }] };
const VIEW = { page: "pg_abcdefghijklmnopqrst", url: "https://pages.example/s/1793828100/NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs/pg_abcdefghijklmnopqrst/index.html", expires: 1793828100 };
const PAGE = VIEW.page as string;
const NOW = VIEW.expires * 1000 - 15 * 60_000;

vi.mock("./app.svelte", () => ({
  app: { hosts: [], hostedPages: { list: [], open: { page: "pg_abcdefghijklmnopqrst", title: "Pick a launch date", url: "https://pages.example/s/1/sig/pg_abcdefghijklmnopqrst/index.html", expires: 1, load: 1 }, opening: "", openError: "", share: { available: false, links: [], findings: [], expires: "7d" } } },
  closeHostedPage: () => {},
  openHostedPage: () => {},
  openSeatOn: () => {},
  publishedPageAddress: () => null,
  attachForReply: () => {},
  replyMachineNear: () => false,
  sendPublishedReply: async () => ({ delivered: true }),
}));

function fake(answers: Array<{ status: number; body?: unknown; text?: string } | Error>) {
  const calls: { method: string; path: string; auth: string }[] = [];
  const fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    calls.push({ method: init?.method ?? "GET", path: new URL(String(input)).pathname, auth: new Headers(init?.headers).get("Authorization") ?? "" });
    const next = answers.shift();
    if (!next) throw new Error("no answer scripted");
    if (next instanceof Error) throw next;
    return new Response(next.status === 204 ? null : (next.text ?? JSON.stringify(next.body ?? {})), { status: next.status });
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

  it("reads a page's text with a read token", async () => {
    const TEXT = { page: PAGE, text: "Plan\n\nOne & two", truncated: false };
    const { pages, calls } = client([{ status: 200, body: TEXT }]);
    expect(await pages.text(PAGE)).toEqual(TEXT);
    expect(calls).toEqual([{ method: "GET", path: `/v1/pages/${PAGE}/text`, auth: "Bearer read-1" }]);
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

// The link.v1 and error.v1 examples from treehouse-servers contract/.
const LINK = { token: "t".repeat(32), page: PAGE, url: `https://share.example/p/${"t".repeat(32)}/`, created: 1793827200, expires: null, files: 1, bytes: 1, digest: "0".repeat(64) };

function sharing(answers: Parameters<typeof fake>[0], shareToken: PagesOptions["shareToken"] | undefined) {
  const server = fake(answers);
  const pages = new PagesClient({ baseUrl: "https://pages-api.example/", fetch: server.fetch, readToken: async () => "read-1", shareToken });
  return { pages, calls: server.calls };
}

describe("public links", () => {
  const share = async (fresh: boolean) => (fresh ? "share-2" : "share-1");

  it("lists with a read token and makes and ends a link with a share token", async () => {
    const { pages, calls } = sharing([{ status: 200, body: { links: [LINK] } }, { status: 201, body: LINK }, { status: 204 }], share);
    expect(await pages.publicLinks(PAGE)).toEqual([LINK]);
    expect(await pages.makePublic(PAGE, { expires: "7d" })).toEqual(LINK);
    await pages.revokePublic(PAGE, LINK.token);
    expect(calls).toEqual([
      { method: "GET", path: `/v1/pages/${PAGE}/public`, auth: "Bearer read-1" },
      { method: "POST", path: `/v1/pages/${PAGE}/public`, auth: "Bearer share-1" },
      { method: "DELETE", path: `/v1/pages/${PAGE}/public/${LINK.token}`, auth: "Bearer share-1" },
    ]);
  });

  it("retries a refused share token once with a fresh one", async () => {
    const { pages, calls } = sharing([{ status: 401, body: { error: "unauthorized", message: "expired" } }, { status: 201, body: LINK }], share);
    await pages.makePublic(PAGE);
    expect(calls.map((call) => call.auth)).toEqual(["Bearer share-1", "Bearer share-2"]);
  });

  it("sends nothing, and never the read token, when a build has no share token", async () => {
    const { pages, calls } = sharing([], undefined);
    await expect(pages.makePublic(PAGE)).rejects.toMatchObject({ code: "forbidden" });
    await expect(pages.revokePublic(PAGE, LINK.token)).rejects.toMatchObject({ code: "forbidden" });
    expect(calls).toEqual([]);
  });

  it("carries the scan's findings on a refusal", async () => {
    const found = [{ rule: "email address", kind: "personal", file: "index.html", line: 12 }];
    const { pages } = sharing([{ status: 409, body: { error: "needs_ack", message: "personal data", findings: found } }], share);
    await expect(pages.makePublic(PAGE)).rejects.toMatchObject({ code: "needs_ack", status: 409, findings: found });
  });
});

describe("seat requests for a public link", () => {
  const share = async (fresh: boolean) => (fresh ? "share-2" : "share-1");
  const REQUEST = { id: "rq_abcdefghijklmnopqrst", page: PAGE, title: "Pick a launch date", digest: "0".repeat(64), expires: "7d", paths: ["index.html"], files: 1, bytes: 1, state: "pending", created: 1793827200, decided: null, findings: [] };

  it("lists pending ones with a read token and answers them with a share token", async () => {
    const { pages, calls } = sharing([{ status: 200, body: { requests: [REQUEST] } }, { status: 201, body: LINK }, { status: 200, body: { ...REQUEST, state: "denied" } }], share);
    expect(await pages.shareRequests()).toEqual([REQUEST]);
    expect(await pages.approveShare(PAGE, REQUEST.id, { acknowledge: true })).toEqual(LINK);
    await pages.denyShare(REQUEST.id);
    expect(calls).toEqual([
      { method: "GET", path: "/v1/share-requests", auth: "Bearer read-1" },
      { method: "POST", path: `/v1/pages/${PAGE}/public`, auth: "Bearer share-1" },
      { method: "POST", path: `/v1/share-requests/${REQUEST.id}/deny`, auth: "Bearer share-1" },
    ]);
  });

  it("approves by request id alone, so the digest and expiry the seat scanned are the ones used", async () => {
    const server = fake([{ status: 201, body: LINK }]);
    const pages = new PagesClient({ baseUrl: "https://pages-api.example/", fetch: server.fetch, readToken: async () => "read-1", shareToken: share });
    await pages.approveShare(PAGE, REQUEST.id);
    const sent = JSON.parse(String(vi.mocked(server.fetch).mock.calls[0]?.[1]?.body));
    expect(sent).toEqual({ request: REQUEST.id });
  });

  it("carries a changed page as digest_changed and sends nothing without a share token", async () => {
    const changed = sharing([{ status: 409, body: { error: "digest_changed", message: "the page changed" } }], share);
    await expect(changed.pages.approveShare(PAGE, REQUEST.id)).rejects.toMatchObject({ code: "digest_changed", status: 409 });
    const none = sharing([], undefined);
    await expect(none.pages.approveShare(PAGE, REQUEST.id)).rejects.toMatchObject({ code: "forbidden" });
    await expect(none.pages.denyShare(REQUEST.id)).rejects.toMatchObject({ code: "forbidden" });
    expect(none.calls).toEqual([]);
  });
});

describe("the page frame", () => {
  it("runs scripts and nothing else: no same-origin, no referrer", async () => {
    expect(PAGE_SANDBOX).toBe("allow-scripts allow-forms allow-downloads");
    const { default: HostedPageReader } = await import("../components/HostedPageReader.svelte");
    const { body } = render(HostedPageReader);
    const frames = body.match(/<iframe[^>]*>/g) ?? [];
    expect(frames).toHaveLength(1);
    expect(frames[0]).toMatch(/\ssandbox="allow-scripts allow-forms allow-downloads"/);
    expect(frames[0]).toMatch(/\sreferrerpolicy="no-referrer"/);
    expect(frames[0]).not.toMatch(/allow-same-origin/);
  });

});
