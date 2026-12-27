// Journey: page dismissals follow the signed-in account (COI-5257). It plays accounts and
// the broker, which never resolve here.
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, screen, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
const scope = globalThis as unknown as { jsdom: { reconfigure(options: { url: string }): void } };
afterEach(() => bed.stop());

const ACCOUNTS = "https://accounts.testbed.invalid";
const BROKER = "https://broker.testbed.invalid";
const json = (status: number, body?: unknown) => new Response(body === undefined ? null : JSON.stringify(body), { status, headers: { "content-type": "application/json" } });

interface Sent {
  method: string;
  auth: boolean;
  body: { decisions?: { pageId: string; dismissed: boolean }[] };
}

/** Accounts holding `set`, or a 404 with no such route. Each call is seen. */
function accounts(set: object[] | null): Sent[] {
  const seen: Sent[] = [];
  const shut = globalThis.fetch;
  vi.stubGlobal("fetch", async (input: string | URL | Request, init?: RequestInit) => {
    const request = new Request(input, init);
    const url = new URL(request.url);
    if (url.origin === BROKER) return json(200, { daemons: [] });
    if (url.origin !== ACCOUNTS) return shut(input, init);
    if (url.pathname === "/v1/auth/handoff") return json(200, { access_token: "acc-1", expires_in: 900, refresh_token: "ref-1", account_id: "acct-1", name: "Tester" });
    if (url.pathname !== "/v1/page-dismissals") return json(404, { error: "not_found", message: "not here" });
    seen.push({ method: request.method, auth: request.headers.has("authorization"), body: request.method === "POST" ? ((await request.json()) as Sent["body"]) : {} });
    return set ? json(200, { dismissals: set }) : json(404, { error: "not_found", message: "not here" });
  });
  return seen;
}

async function signIn(): Promise<void> {
  vi.stubEnv("VITE_TREEHOUSE_ACCOUNTS_URL", ACCOUNTS);
  vi.stubEnv("VITE_TREEHOUSE_BROKER_URL", BROKER);
  vi.stubEnv("VITE_TREEHOUSE_SIGNIN", "hop");
  await bed.reload();
  fireEvent.click(await until(() => screen.queryByRole("button", { name: "Sign in with a passkey" }), "Sign in with a passkey"));
  const kept = await until(() => Object.values(sessionStorage).map((value) => JSON.parse(value) as { state?: string }).find((hop) => hop.state), "the hop to keep its state");
  scope.jsdom.reconfigure({ url: `${location.origin}/?code=code-1&state=${kept.state}` });
  await bed.reload();
  await until(() => screen.queryByText("Signed in as Tester."), "the sign-in to finish");
}

const now = Date.now();
const away = (id: string) => ({ pageId: id, at: now, dismissed: true });

it("takes the account's set on sign-in, and sends a new dismissal", async () => {
  bed = await startBed({ device: "phone" });
  const seen = accounts([away("pg_app")]);
  await signIn();
  const { pageMemory } = await import("../lib/page-dismissals.svelte");
  await until(() => pageMemory.dismissed.pg_app, "the account's dismissal to arrive");
  expect(seen[0]).toMatchObject({ method: "GET", auth: true });

  const { dismissPages } = await import("../lib/app.svelte");
  dismissPages([{ id: "pg_here", waiting: false, changed: 0 }]);
  await until(() => seen.find((call) => call.method === "POST"), "the dismissal to be sent");
  const post = seen.find((call) => call.method === "POST")!;
  expect(post.auth).toBe(true);
  expect(post.body.decisions).toEqual([expect.objectContaining({ pageId: "pg_here", dismissed: true })]);
});

it("sends nothing more once accounts says it has no such route", async () => {
  bed = await startBed({ device: "phone" });
  const seen = accounts(null);
  await signIn();
  await until(() => seen.length, "the first read");
  const { dismissPages } = await import("../lib/app.svelte");
  dismissPages([{ id: "pg_here", waiting: false, changed: 0 }]);
  await new Promise((done) => setTimeout(done, 200));
  expect(seen.map((call) => call.method), "one read, then quiet").toEqual(["GET"]);
});
