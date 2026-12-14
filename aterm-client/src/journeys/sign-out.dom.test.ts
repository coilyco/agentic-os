// Journey: sign out of the Treehouse account from Settings (COI-3980). The Treehouse
// build names accounts and a broker that never resolve, so this journey plays both.
// The 44px target and sideways scroll are layout, so not here.
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, screen, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
const scope = globalThis as unknown as { jsdom: { reconfigure(options: { url: string }): void } };
afterEach(() => bed.stop());

const ACCOUNTS = "https://accounts.testbed.invalid";
const BROKER = "https://broker.testbed.invalid";
const json = (status: number, body?: unknown) => new Response(body === undefined ? null : JSON.stringify(body), { status, headers: { "content-type": "application/json" } });

/** Accounts and the broker as the real ones answer, and every logout accounts saw. */
function services(everywhere: () => number = () => 204): string[] {
  const logouts: string[] = [];
  const shut = globalThis.fetch;
  vi.stubGlobal("fetch", async (input: string | URL | Request, init?: RequestInit) => {
    const request = new Request(input, init);
    const url = new URL(request.url);
    if (url.origin === ACCOUNTS) {
      if (url.pathname === "/v1/auth/handoff") return json(200, { access_token: "acc-1", expires_in: 900, refresh_token: "ref-1", account_id: "acct-1", name: "Tester" });
      if (url.pathname === "/v1/auth/logout") {
        logouts.push(request.headers.get("authorization") ?? "");
        return json(204);
      }
      if (url.pathname === "/v1/auth/logout-all") {
        const status = everywhere();
        logouts.push(`all ${status} ${request.headers.get("authorization") ?? ""}`);
        return status === 204 ? json(204) : json(status, { error: "internal", message: "no" });
      }
      return json(404, { error: "not_found", message: "not here" });
    }
    if (url.origin === BROKER) return json(200, { daemons: [] });
    return shut(input, init);
  });
  return logouts;
}

const signInButton = () => screen.queryByRole("button", { name: "Sign in with a passkey" });

/** Signed in through the hop, with the Account section of Settings open. */
async function accountSettings(everywhere?: () => number): Promise<{ account: HTMLElement; logouts: string[] }> {
  vi.stubEnv("VITE_TREEHOUSE_ACCOUNTS_URL", ACCOUNTS);
  vi.stubEnv("VITE_TREEHOUSE_BROKER_URL", BROKER);
  vi.stubEnv("VITE_TREEHOUSE_SIGNIN", "hop");
  bed = await startBed({ device: "phone" });
  const logouts = services(everywhere);
  await bed.reload();

  fireEvent.click(await until(signInButton, "Sign in with a passkey"));
  // Accounts' page sends the browser back with a code and the state this page kept.
  const kept = await until(() => Object.values(sessionStorage).map((value) => JSON.parse(value) as { state?: string }).find((hop) => hop.state), "the hop to keep its state");
  scope.jsdom.reconfigure({ url: `${location.origin}/?code=code-1&state=${kept.state}` });
  await bed.reload();
  await until(() => screen.queryByText("Signed in as Tester."), "the sign-in to finish");

  fireEvent.click(await screen.findByRole("tab", { name: /^this Mac/ }));
  const overview = await until(() => screen.queryByRole("region", { name: "Seats" }), "the overview");
  fireEvent.click(await until(() => within(overview).queryByRole("button", { name: "Settings" }), "Settings"));
  expect(await screen.findByRole("heading", { name: "Settings", level: 1 })).toBeTruthy();
  const account = await screen.findByRole("region", { name: "Account" });
  return { account, logouts };
}

it("ends the session at accounts from Settings and lands on sign-in", async () => {
  const { account, logouts } = await accountSettings();
  expect(account.textContent).toContain("Signed in as Tester.");
  expect(account.textContent, "it says what sign-out keeps").toContain("This device keeps its passkey and its key");

  fireEvent.click(within(account).getByRole("button", { name: "Sign out" }));
  const again = await until(signInButton, "sign-in again");
  expect(screen.queryByRole("heading", { name: "Settings", level: 1 })).toBeNull();
  expect(document.activeElement, "focus lands on sign-in").toBe(again);
  expect(logouts, "accounts was told, with the session's token").toEqual(["Bearer acc-1"]);
});

it("signs every device out only after a yes, and says so when accounts did not (COI-4667)", async () => {
  let answer = 500;
  const { account, logouts } = await accountSettings(() => answer);
  const ask = () => within(account).getByRole("button", { name: "Sign out everywhere" });
  fireEvent.click(ask());
  const confirm = await until(() => within(account).queryByRole("group", { name: "Sign out everywhere?" }), "the question");
  await until(() => document.activeElement === within(confirm).getByRole("button", { name: "Cancel" }), "focus on Cancel");
  fireEvent.click(within(confirm).getByRole("button", { name: "Cancel" }));
  await until(() => document.activeElement === ask(), "focus back on the button");
  expect(logouts, "a no sends nothing").toEqual([]);

  fireEvent.click(ask());
  fireEvent.click(await screen.findByRole("button", { name: "Yes, sign out everywhere" }));
  await until(() => within(account).queryByRole("alert"), "the failure");
  expect(account.textContent).toContain("Signed in as Tester.");

  answer = 204;
  fireEvent.click(screen.getByRole("button", { name: "Yes, sign out everywhere" }));
  await until(signInButton, "sign-in again");
  expect(logouts, "and no second logout for this session").toEqual(["all 500 Bearer acc-1", "all 204 Bearer acc-1"]);
});
