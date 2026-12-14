// COI-3752: in the app, Notify when closed registers the push plugin's token with the
// broker, and off drops it. The Treehouse build names accounts and a broker that never
// resolve, so this journey plays both, and the plugin, itself.
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, screen, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
const scope = globalThis as unknown as { __TAURI__?: unknown; jsdom: { reconfigure(options: { url: string }): void } };
afterEach(async () => {
  delete scope.__TAURI__;
  await bed.stop();
});

const ACCOUNTS = "https://accounts.testbed.invalid";
const BROKER = "https://broker.testbed.invalid";
const TOKEN = "fcm-testbed:token_1";

type Sent = { path: string; body: unknown };

/** The push and notification plugins as the page sees them. `register` may reject. */
function plugin(register: { code: string } | null = null): void {
  let made: string | null = null;
  scope.__TAURI__ = {
    core: {
      invoke: async (command: string) => {
        if (command === "plugin:notification|is_permission_granted" || command === "mac_notification_state") return true;
        if (command === "plugin:push|register") {
          if (register) throw { code: register.code, message: "refused" };
          made = TOKEN;
          return { token: made, device: "Pixel 8" };
        }
        if (command === "plugin:push|token") return made;
        return null;
      },
      addPluginListener: async () => ({ unregister: async () => {} }),
    },
  };
}

const json = (status: number, body?: unknown) => new Response(body === undefined ? null : JSON.stringify(body), { status, headers: { "content-type": "application/json" } });

/** Accounts trades a code for a session, and the broker records what reaches it. */
function services(): Sent[] {
  const sent: Sent[] = [];
  const shut = globalThis.fetch;
  vi.stubGlobal("fetch", async (input: string | URL | Request, init?: RequestInit) => {
    const request = new Request(input, init);
    const url = new URL(request.url);
    if (url.origin === ACCOUNTS) {
      if (url.pathname === "/v1/auth/handoff") return json(200, { access_token: "acc-1", expires_in: 900, refresh_token: "ref-1", account_id: "acct-1", name: "Tester" });
      return json(404, { error: "not_found", message: "not here" });
    }
    if (url.origin === BROKER) {
      if (url.pathname === "/v1/daemons") return json(200, { daemons: [] });
      sent.push({ path: url.pathname, body: request.method === "POST" ? await request.json() : undefined });
      return json(204);
    }
    return shut(input, init);
  });
  return sent;
}

async function start(register: { code: string } | null = null) {
  vi.stubEnv("VITE_TREEHOUSE_ACCOUNTS_URL", ACCOUNTS);
  vi.stubEnv("VITE_TREEHOUSE_BROKER_URL", BROKER);
  vi.stubEnv("VITE_TREEHOUSE_SIGNIN", "hop");
  bed = await startBed({ device: "phone" });
  plugin(register);
  const sent = services();
  await bed.reload();
  return sent;
}

// Accounts' page sends the browser back with a code and the state this page kept.
async function signIn(): Promise<void> {
  fireEvent.click(await screen.findByRole("button", { name: "Sign in with a passkey" }));
  const kept = await until(() => Object.values(sessionStorage).map((value) => JSON.parse(value) as { state?: string }).find((hop) => hop.state), "the hop to keep its state");
  scope.jsdom.reconfigure({ url: `${location.origin}/?code=code-1&state=${kept.state}` });
  await bed.reload();
  await until(() => screen.queryByText("Signed in as Tester."), "the sign-in to finish");
}

async function settings() {
  fireEvent.click(await screen.findByRole("tab", { name: /^this Mac/ }));
  fireEvent.click(await until(() => screen.queryByRole("region", { name: "Seats" }) && within(screen.queryByRole("region", { name: "Seats" })!).queryByRole("button", { name: "Settings" }), "the Settings entry"));
  const open = await screen.findByRole("region", { name: "Settings" });
  return { open, toggle: () => within(open).getByRole<HTMLInputElement>("switch", { name: "Notify when closed" }) };
}

it("signed out, the switch says to sign in and cannot turn on", async () => {
  const sent = await start();
  const { open, toggle } = await settings();
  expect(toggle().disabled).toBe(true);
  expect(open.querySelector("#alerts-push-note")?.textContent).toBe("Sign in to your Treehouse account to turn this on.");
  expect(sent).toEqual([]);
});

it("on registers the token with the broker, and off drops it", async () => {
  const sent = await start();
  await signIn();
  const { toggle } = await settings();
  expect(toggle().disabled).toBe(false);
  expect(toggle().checked).toBe(false);

  fireEvent.click(toggle());
  await until(() => toggle().checked, "the switch to turn on");
  await expect.poll(() => sent).toEqual([{ path: "/v1/push/apps", body: { platform: "android", token: TOKEN, device: "Pixel 8" } }]);

  fireEvent.click(toggle());
  await until(() => !toggle().checked, "the switch to turn off");
  await expect.poll(() => sent.at(-1)).toEqual({ path: "/v1/push/apps/unregister", body: { token: TOKEN } });
  expect(localStorage.getItem("aterm.app-push.v1"), "off is kept on this device").toBeNull();
  expect(sent).toHaveLength(2);
});

// A phone build without the server's config says it is not set up. The Mac app, which has
// no push service, says it cannot show them closed.
it.each([
  ["a phone build", "Mozilla/5.0 (Linux; Android 15; Pixel 7) AppleWebKit/537.36 Chrome/130.0 Mobile Safari/537.36", "Notifications with the app closed are not set up on this server. Notifications while the app is open still work."],
  ["the Mac app", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko)", "This app cannot show notifications while it is closed. Notifications while it is open still work."],
] as const)("%s with no push says plainly it is not set up, and the switch stays off", async (_name, agent, words) => {
  Object.defineProperty(navigator, "userAgent", { value: agent, configurable: true });
  const sent = await start({ code: "push_off" });
  await signIn();
  const { open, toggle } = await settings();
  fireEvent.click(toggle());
  const note = await until(() => within(open).queryByRole("alert"), "the refusal in words");
  expect(note.textContent).toBe(words);
  expect(toggle().checked).toBe(false);
  expect(sent).toEqual([]);
});
