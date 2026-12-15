// Journey: the account's passkeys as cards (COI-5249). Accounts and broker are played.
// A passkey is made on accounts' own page, so Create only leaves.
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, screen, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
let googleLinked = false;
let staleSignIn = false;
const scope = globalThis as unknown as { jsdom: { reconfigure(options: { url: string }): void } };
afterEach(() => {
  googleLinked = false;
  staleSignIn = false;
  bed.stop();
});

const ACCOUNTS = "https://accounts.testbed.invalid";
const BROKER = "https://broker.testbed.invalid";
const json = (status: number, body?: unknown) => new Response(body === undefined ? null : JSON.stringify(body), { status, headers: { "content-type": "application/json" } });

interface Passkey {
  id: string;
  label: string;
  provider?: string;
  created?: number;
  last_used?: number;
  current?: boolean;
  transports?: string[];
}

/** Accounts as the real one answers: the list it keeps, and each request seen. */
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
    if (path === "/v1/auth/credentials/grant") {
      if (staleSignIn) {
        staleSignIn = false;
        return json(403, { error: "forbidden", message: "stale" });
      }
      return json(200, { grant: "ABCDE-FGHJK", expires_in: 120 });
    }
    const id = decodeURIComponent(path.split("/").at(-1)!);
    if (request.method === "PATCH") {
      const held = passkeys.find((each) => each.id === id);
      if (!held) return json(404, { error: "not_found", message: "no" });
      held.label = ((await request.json()) as { label: string }).label;
      return json(200, held);
    }
    if (request.method === "DELETE") {
      passkeys.splice(passkeys.findIndex((each) => each.id === id), 1);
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

const two = (): Passkey[] => [
  { id: "a", label: "iCloud Keychain", provider: "iCloud Keychain", created: 1_800_000_000, last_used: 1_800_100_000, current: true, transports: ["internal", "hybrid"] },
  { id: "b", label: "Passkey" },
];

it("shows one card per passkey, with only what accounts can say", async () => {
  const { section } = await passkeySettings(two());
  const first = await until(() => within(section).queryByRole("listitem", { name: "iCloud Keychain" }), "the first card");
  expect(within(first).getByText("This device")).toBeTruthy();
  expect(first.textContent).toContain("On a device");
  expect(first.textContent).toMatch(/Created .*2027|Created .*2026|Created /);
  expect(first.textContent).toContain("Last used");
  const legacy = within(section).getByRole("listitem", { name: "Passkey" });
  expect(legacy.textContent, "a legacy passkey is a name and its buttons").not.toMatch(/Created|Last used|This device|On a/);
  expect(section.textContent).not.toMatch(/synced|device-bound|before dates were kept/i);
});

it("removes one only after a confirm, says so, and never offers to remove the last", async () => {
  const { section, seen } = await passkeySettings(two());
  await until(() => within(section).queryByRole("listitem", { name: "Passkey" }), "the cards");
  fireEvent.click(within(section).getByRole("button", { name: "Remove Passkey" }));
  const ask = await until(() => within(section).queryByRole("alertdialog", { name: "Remove passkey?" }), "the question");
  fireEvent.click(within(ask).getByRole("button", { name: "Cancel" }));
  expect(seen.some((line) => line.startsWith("DELETE")), "a cancel deletes nothing").toBe(false);

  fireEvent.click(within(section).getByRole("button", { name: "Remove Passkey" }));
  fireEvent.click(await within(section).findByRole("button", { name: "Remove passkey" }));
  const done = await until(() => within(section).queryByRole("status", { name: "Passkey removed" }), "the success message");
  expect(done.textContent).toContain("can no longer be used with any device");
  expect(seen.filter((line) => line.startsWith("DELETE")), "with the session's token").toEqual(["DELETE /v1/auth/credentials/b bearer"]);
  await until(() => within(section).queryByText(/only passkey/), "the last-passkey note");
  expect(within(section).queryByRole("button", { name: /^Remove / }), "the last passkey has no Remove").toBeNull();
});

it("renames a passkey", async () => {
  const { section, seen } = await passkeySettings(two());
  await until(() => within(section).queryByRole("listitem", { name: "Passkey" }), "the cards");
  fireEvent.click(within(section).getByRole("button", { name: "Rename Passkey" }));
  fireEvent.input(await within(section).findByLabelText("Name for this passkey"), { target: { value: "Work laptop" } });
  fireEvent.click(within(section).getByRole("button", { name: "Save" }));
  await until(() => within(section).queryByRole("listitem", { name: "Work laptop" }), "the new name");
  expect(seen).toContain("PATCH /v1/auth/credentials/b bearer");
});

it("leaves for accounts' page to create one, and comes back to Settings", async () => {
  const { section } = await passkeySettings(two());
  await until(() => within(section).queryByRole("listitem", { name: "Passkey" }), "the cards");
  fireEvent.click(within(section).getByRole("button", { name: "Create a passkey" }));
  const kept = await until(() => Object.values(sessionStorage).map((value) => JSON.parse(value) as { state?: string; intent?: string }).find((hop) => hop.intent), "the hop to keep its intent");
  expect(kept.intent).toBe("add");
  scope.jsdom.reconfigure({ url: `${location.origin}/?code=code-2&state=${kept.state}&added=1` });
  await bed.reload();
  const back = await until(() => screen.queryByRole("region", { name: "Passkeys" }), "Settings to open on the way back");
  await until(() => within(back).queryByText(/Back from the accounts page/), "the note");
});

it("shows a Google hint only when Google is linked", async () => {
  const quiet = await passkeySettings(two());
  await until(() => within(quiet.section).queryByRole("listitem", { name: "Passkey" }), "the cards");
  expect(quiet.section.textContent).not.toContain("Google is linked");
  bed.stop();
  googleLinked = true;
  const linked = await passkeySettings(two());
  await until(() => within(linked.section).queryByText(/Google is linked here/), "the hint");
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

it("shows a code for another browser: plain text, expiring, no link and no copy button", async () => {
  const { section, seen } = await passkeySettings(two());
  await until(() => within(section).queryByRole("listitem", { name: "Passkey" }), "the cards");
  fireEvent.click(within(section).getByRole("button", { name: "Add a passkey on another browser" }));
  const panel = await until(() => within(section).queryByRole("group", { name: "Code for another browser" }), "the code");
  expect(within(panel).getByLabelText("Code").textContent).toBe("ABCDE-FGHJK");
  expect(panel.textContent).toMatch(/Expires in [12]:\d\d/);
  expect(panel.textContent).toContain("Add this browser to my account");
  expect(panel.querySelector("a, [href]"), "no link").toBeNull();
  expect(within(panel).queryByRole("button", { name: /copy/i })).toBeNull();
  expect(seen).toContain("POST /v1/auth/credentials/grant bearer");
  fireEvent.click(within(panel).getByRole("button", { name: "Done" }));
  await until(() => !within(section).queryByRole("group", { name: "Code for another browser" }), "the code to clear");
});

it("after a stale sign-in, confirms on accounts' page and shows the code on the way back", async () => {
  const { section } = await passkeySettings(two());
  await until(() => within(section).queryByRole("listitem", { name: "Passkey" }), "the cards");
  staleSignIn = true;
  fireEvent.click(within(section).getByRole("button", { name: "Add a passkey on another browser" }));
  const kept = await until(() => Object.values(sessionStorage).map((value) => JSON.parse(value) as { state?: string; intent?: string }).find((hop) => hop.intent), "the hop to keep its intent");
  expect(kept.intent).toBe("code");
  scope.jsdom.reconfigure({ url: `${location.origin}/?code=code-3&state=${kept.state}` });
  await bed.reload();
  const back = await until(() => screen.queryByRole("region", { name: "Passkeys" }), "Settings to open on the way back");
  const panel = await until(() => within(back).queryByRole("group", { name: "Code for another browser" }), "the code");
  expect(within(panel).getByLabelText("Code").textContent).toBe("ABCDE-FGHJK");
});
