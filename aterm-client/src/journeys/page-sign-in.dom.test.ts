// COI-5136: a page link opened signed out starts the passkey prompt itself, and a prompt
// the person closes leaves the card with its error and its button, not a second prompt.
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, screen, startBed, until, within, type Bed } from "./bed.ts";

declare const jsdom: { reconfigure(options: { url: string }): void };

let bed: Bed;
afterEach(async () => {
  await bed.stop();
  // Only this file's own stubs go, since the bed's must outlive its own stop.
  delete (navigator as { credentials?: unknown }).credentials;
  vi.restoreAllMocks();
});

const PAGE = `pg_${"a".repeat(20)}`;
const ACCOUNTS = "https://accounts.testbed.invalid";
const BROKER = "https://broker.testbed.invalid";
const PAGES = "https://pages.testbed.invalid";
const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { "content-type": "application/json" } });

/** Accounts opens a passkey ceremony, and the browser's prompt is closed each time. */
function closedPrompts(): { prompts: () => number; begins: () => number } {
  let prompts = 0;
  let begins = 0;
  const shut = globalThis.fetch;
  vi.stubGlobal("fetch", async (input: string | URL | Request, init?: RequestInit) => {
    const request = new Request(input, init);
    const url = new URL(request.url);
    if (url.origin === ACCOUNTS && url.pathname === "/v1/auth/login/begin") {
      begins++;
      return json(200, { ceremony: "c1", options: { challenge: "AAAA" } });
    }
    if (url.origin === BROKER) return json(200, { daemons: [] });
    return shut(input, init);
  });
  vi.stubGlobal("PublicKeyCredential", class {});
  Object.defineProperty(navigator, "credentials", {
    configurable: true,
    value: {
      create: async () => null,
      get: async () => {
        prompts++;
        throw new DOMException("closed", "NotAllowedError");
      },
    },
  });
  return { prompts: () => prompts, begins: () => begins };
}

const button = () => within(screen.getByRole("button", { name: "Not now" }).closest("div")!.parentElement!).queryByRole("button", { name: "Sign in with a passkey" });

it("asks for the passkey by itself, and a closed prompt leaves the error and the button, with no second prompt", async () => {
  vi.stubEnv("VITE_TREEHOUSE_ACCOUNTS_URL", ACCOUNTS);
  vi.stubEnv("VITE_TREEHOUSE_BROKER_URL", BROKER);
  vi.stubEnv("VITE_TREEHOUSE_PAGES_URL", PAGES);
  bed = await startBed({ device: "phone" });
  const ceremony = closedPrompts();
  jsdom.reconfigure({ url: `${location.origin}/?page=${PAGE}` });
  await bed.reload();

  // The sign-in screen behind says it too, so the card is found by its own button.
  const card = await until(() => screen.queryByRole("button", { name: "Not now" })?.closest("div")?.parentElement, "the card");
  const failure = await until(() => within(card).queryByRole("alert"), "the failure to be said");
  expect(ceremony.prompts(), "the prompt came up with no tap").toBe(1);
  expect(failure.textContent, "in the app's words, not the browser's").toContain("The passkey prompt was closed or timed out");
  expect(button(), "the button stays for a person to try again").not.toBeNull();
  expect(window.location.search, "the address no longer names the page").toBe("");

  await new Promise((resolve) => setTimeout(resolve, 150));
  expect(ceremony.begins(), "nothing started a second ceremony").toBe(1);
  expect(ceremony.prompts()).toBe(1);

  fireEvent.click(button()!);
  await until(() => ceremony.prompts() === 2, "the tap to ask again");
});

it("does nothing on its own when the address names no page", async () => {
  vi.stubEnv("VITE_TREEHOUSE_ACCOUNTS_URL", ACCOUNTS);
  vi.stubEnv("VITE_TREEHOUSE_BROKER_URL", BROKER);
  vi.stubEnv("VITE_TREEHOUSE_PAGES_URL", PAGES);
  bed = await startBed({ device: "phone" });
  const ceremony = closedPrompts();
  await bed.reload();
  await new Promise((resolve) => setTimeout(resolve, 150));
  expect(ceremony.prompts()).toBe(0);
});
