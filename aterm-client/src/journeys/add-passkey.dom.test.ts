// Journey: add and remove a passkey from Settings (COI-5249). It plays accounts and the
// broker, which never resolve here, and stands in for the passkey prompt.
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, screen, startBed, until, within, type Bed } from "./bed.ts";

vi.mock("../lib/passkey", async (original) => ({
  ...(await original<typeof import("../lib/passkey")>()),
  getCredential: vi.fn(async () => ({ id: "old", response: "assert" })),
  createCredential: vi.fn(async () => ({ id: "new", response: "attest" })),
}));

let bed: Bed;
const scope = globalThis as unknown as { jsdom: { reconfigure(options: { url: string }): void } };
let googleLinked = false;
afterEach(() => {
  googleLinked = false;
  bed.stop();
});

const ACCOUNTS = "https://accounts.testbed.invalid";
const BROKER = "https://broker.testbed.invalid";
const json = (status: number, body?: unknown) => new Response(body === undefined ? null : JSON.stringify(body), { status, headers: { "content-type": "application/json" } });

interface Passkey {
  id: string;
  label: string;
  created?: number;
}

/** Accounts as the real one answers: a passkey list it keeps, and each request seen. */
function services(passkeys: Passkey[]): string[] {
  const seen: string[] = [];
  const shut = globalThis.fetch;
  vi.stubGlobal("fetch", async (input: string | URL | Request, init?: RequestInit) => {
    const request = new Request(input, init);
    const url = new URL(request.url);
    if (url.origin === BROKER) return json(200, { daemons: [] });
    if (url.origin !== ACCOUNTS) return shut(input, init);
    const path = url.pathname;
    if (path === "/v1/auth/handoff") return json(200, { access_token: "acc-1", expires_in: 900, refresh_token: "ref-1", account_id: "acct-1", name: "Tester" });
    seen.push(`${request.method} ${path}${request.headers.get("authorization") ? " bearer" : ""}`);
    if (path === "/v1/auth/credentials") return json(200, { credentials: passkeys, google_linked: googleLinked });
    if (path.endsWith("/grant/begin") || path === "/v1/auth/credentials/begin") return json(200, { ceremony: "c", options: { publicKey: {} } });
    if (path.endsWith("/grant/finish")) return json(200, { grant: "ABCDE-FGHJK", expires_in: 120 });
    if (path === "/v1/auth/credentials/finish") {
      passkeys.push({ id: "new", label: "Chrome", created: 1_800_000_100 });
      return json(200, { credential: passkeys.at(-1) });
    }
    if (request.method === "DELETE") {
      passkeys.splice(passkeys.findIndex((each) => path.endsWith(encodeURIComponent(each.id))), 1);
      return json(204);
    }
    return json(404, { error: "not_found", message: "not here" });
  });
  return seen;
}

const signInButton = () => screen.queryByRole("button", { name: "Sign in with a passkey" });

async function passkeySettings(passkeys: Passkey[]): Promise<{ section: HTMLElement; seen: string[] }> {
  vi.stubEnv("VITE_TREEHOUSE_ACCOUNTS_URL", ACCOUNTS);
  vi.stubEnv("VITE_TREEHOUSE_BROKER_URL", BROKER);
  vi.stubEnv("VITE_TREEHOUSE_SIGNIN", "hop");
  bed = await startBed({ device: "phone" });
  const seen = services(passkeys);
  await bed.reload();
  fireEvent.click(await until(signInButton, "Sign in with a passkey"));
  const kept = await until(() => Object.values(sessionStorage).map((value) => JSON.parse(value) as { state?: string }).find((hop) => hop.state), "the hop to keep its state");
  scope.jsdom.reconfigure({ url: `${location.origin}/?code=code-1&state=${kept.state}` });
  await bed.reload();
  await until(() => screen.queryByText("Signed in as Tester."), "the sign-in to finish");
  fireEvent.click(await screen.findByRole("tab", { name: /^this Mac/ }));
  const overview = await until(() => screen.queryByRole("region", { name: "Seats" }), "the overview");
  fireEvent.click(await until(() => within(overview).queryByRole("button", { name: "Settings" }), "Settings"));
  const section = await until(() => screen.queryByRole("region", { name: "Passkeys" }), "the passkeys");
  return { section, seen };
}

it("lists the passkeys, and removes one after a yes", async () => {
  const { section, seen } = await passkeySettings([{ id: "a", label: "Firefox", created: 1_800_000_000 }, { id: "b", label: "Chrome" }]);
  await until(() => within(section).queryByText("Firefox"), "the list");
  expect(section.textContent).toContain("Added before dates were kept");

  fireEvent.click(within(section).getByRole("button", { name: "Remove Chrome" }));
  const ask = await until(() => within(section).queryByRole("group", { name: "Remove Chrome?" }), "the question");
  fireEvent.click(within(ask).getByRole("button", { name: "Cancel" }));
  expect(seen.some((line) => line.startsWith("DELETE")), "a no deletes nothing").toBe(false);

  fireEvent.click(within(section).getByRole("button", { name: "Remove Chrome" }));
  fireEvent.click(await screen.findByRole("button", { name: "Yes, remove it" }));
  await until(() => within(section).queryByText("Removed Chrome."), "the removal");
  expect(seen.filter((line) => line.startsWith("DELETE")), "with the session's token").toEqual(["DELETE /v1/auth/credentials/b bearer"]);
  expect(within(section).queryByRole("button", { name: /^Remove/ }), "the last passkey has no Remove").toBeNull();
});

it("adds a passkey on this device with two prompts and no link", async () => {
  const { section, seen } = await passkeySettings([{ id: "a", label: "Firefox", created: 1_800_000_000 }]);
  await until(() => within(section).queryByText("Firefox"), "the list");
  fireEvent.input(within(section).getByLabelText(/Name for a new passkey/), { target: { value: "Chrome" } });
  fireEvent.click(within(section).getByRole("button", { name: "Add a passkey on this device" }));
  await until(() => within(section).queryByText(/^Added Chrome\./), "the new passkey");
  expect(seen.filter((line) => line.includes("/credentials/")).map((line) => line.replace(/ bearer$/, ""))).toEqual([
    "POST /v1/auth/credentials/grant/begin",
    "POST /v1/auth/credentials/grant/finish",
    "POST /v1/auth/credentials/begin",
    "POST /v1/auth/credentials/finish",
  ]);
  expect(await until(() => within(section).queryByText("Chrome"), "the list again")).toBeTruthy();
});

it("shows a code and a QR for another browser, never a link, and clears them on Done", async () => {
  const { section } = await passkeySettings([{ id: "a", label: "Firefox", created: 1_800_000_000 }]);
  await until(() => within(section).queryByText("Firefox"), "the list");
  fireEvent.click(within(section).getByRole("button", { name: "Add a passkey in another browser" }));
  const panel = await until(() => within(section).queryByRole("group", { name: "Code for another browser" }), "the code");
  expect(within(panel).getByLabelText("Code").textContent).toBe("ABCDE-FGHJK");
  expect(within(panel).getByRole("img", { name: /QR code/ })).toBeTruthy();
  expect(panel.querySelector("a, [href]"), "no link and no copy button").toBeNull();
  expect(within(panel).queryByRole("button", { name: /copy/i })).toBeNull();
  expect(panel.textContent).toContain(ACCOUNTS);
  expect(panel.textContent).not.toContain("#add=");
  fireEvent.click(within(panel).getByRole("button", { name: "Done" }));
  await until(() => !within(section).queryByRole("group", { name: "Code for another browser" }), "the code to clear");
});

it("shows no Passkeys section when accounts has no such routes yet", async () => {
  vi.stubEnv("VITE_TREEHOUSE_ACCOUNTS_URL", ACCOUNTS);
  vi.stubEnv("VITE_TREEHOUSE_BROKER_URL", BROKER);
  vi.stubEnv("VITE_TREEHOUSE_SIGNIN", "hop");
  bed = await startBed({ device: "phone" });
  const shut = globalThis.fetch;
  vi.stubGlobal("fetch", async (input: string | URL | Request, init?: RequestInit) => {
    const url = new URL(new Request(input, init).url);
    if (url.origin === ACCOUNTS && url.pathname === "/v1/auth/handoff") return json(200, { access_token: "acc-1", expires_in: 900, refresh_token: "ref-1", account_id: "acct-1", name: "Tester" });
    if (url.origin === ACCOUNTS) return json(404, { error: "not_found", message: "not here" });
    if (url.origin === BROKER) return json(200, { daemons: [] });
    return shut(input, init);
  });
  await bed.reload();
  fireEvent.click(await until(signInButton, "Sign in with a passkey"));
  const kept = await until(() => Object.values(sessionStorage).map((value) => JSON.parse(value) as { state?: string }).find((hop) => hop.state), "the hop to keep its state");
  scope.jsdom.reconfigure({ url: `${location.origin}/?code=code-1&state=${kept.state}` });
  await bed.reload();
  await until(() => screen.queryByText("Signed in as Tester."), "the sign-in to finish");
  fireEvent.click(await screen.findByRole("tab", { name: /^this Mac/ }));
  const overview = await until(() => screen.queryByRole("region", { name: "Seats" }), "the overview");
  fireEvent.click(await until(() => within(overview).queryByRole("button", { name: "Settings" }), "Settings"));
  await screen.findByRole("region", { name: "Account" });
  await new Promise((done) => setTimeout(done, 300));
  expect(screen.queryByRole("region", { name: "Passkeys" })).toBeNull();
});

it("shows a Google hint only when Google is linked", async () => {
  const quiet = await passkeySettings([{ id: "a", label: "Firefox", created: 1_800_000_000 }]);
  await until(() => within(quiet.section).queryByText("Firefox"), "the list");
  expect(quiet.section.textContent).not.toContain("Google is linked");
  bed.stop();
  googleLinked = true;
  const linked = await passkeySettings([{ id: "a", label: "Firefox", created: 1_800_000_000 }]);
  await until(() => within(linked.section).queryByText(/Google is linked here/), "the hint");
});
