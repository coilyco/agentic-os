// Journey: a seat asked for a guarded action, and the app brings it up full screen,
// focused, before anything else. Approve and Deny are each signed.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
const scope = globalThis as unknown as { __TAURI__?: unknown; signed: string[]; challenges: string[] };
afterEach(async () => {
  delete scope.__TAURI__;
  await bed.stop();
});

// The app's devicekey plugin, as a page sees it. `sign_approval` is the approval prefix's
// own command. `refuses` fails it, as an older app would. `hangs` never answers.
function plugin(how: "signs" | "refuses" | "hangs" = "signs"): void {
  scope.signed = [];
  scope.challenges = [];
  scope.__TAURI__ = {
    core: {
      invoke: async (command: string, args?: { challenge?: string }) => {
        if (!command.startsWith("plugin:devicekey|")) return null;
        if (command.endsWith("status")) return { enrolled: true, key_id: "k1", biometric: "ready" };
        scope.signed.push(command);
        if (args?.challenge) scope.challenges.push(args.challenge);
        if (how === "hangs") return new Promise(() => {});
        if (how === "refuses" && command.endsWith("sign_approval")) throw new Error("Command sign_approval not found");
        return { key_id: "k1", signature: "SIG" };
      },
    },
  };
}

async function toThisMac(how: Parameters<typeof plugin>[0], pending: Parameters<Bed["mock"]["openApproval"]>[0][]) {
  bed = await startBed({ approvals: true });
  pending.forEach((one) => bed.mock.openApproval(one));
  plugin(how);
  await bed.reload();
  await bed.pickHost();
  return until(() => screen.queryByRole("alertdialog"), "the approval prompt");
}
const status = (text: string | RegExp) => until(() => screen.queryAllByRole("status").find((each) => (typeof text === "string" ? each.textContent?.includes(text) : text.test(each.textContent ?? ""))), `a status reading ${text}`);

it("an approval comes up first and focused, and Approve signs with the app's approval command", async () => {
  const prompt = await toThisMac("signs", [{ id: "ap1" }]);
  expect(prompt.getAttribute("aria-label") ?? prompt.textContent).toContain("Approve passkey enroll?");
  expect(prompt.textContent).toContain("Mint a passkey enrollment code that expires in 10 minutes");
  expect(prompt.textContent).toContain("Asked by Imp-Dragonfly.");
  const heading = within(prompt).getByRole("heading", { name: "Approve passkey enroll?" });
  await until(() => document.activeElement === heading, "the prompt to take focus, on its heading");

  fireEvent.click(within(prompt).getByRole("button", { name: "Approve" }));
  await until(() => !screen.queryByRole("alertdialog"), "the prompt to go");
  await status("Approved. The seat can go on.");
  expect(bed.mock.approvalAnswers).toEqual([{ approval_id: "ap1", approve: true, key_id: "k1", signature: "SIG" }]);
  expect(scope.signed, "the unlock command never signs an approval").toEqual(["plugin:devicekey|sign_approval"]);
});

it("Deny is signed too, and Not now or Escape puts the prompt off without answering", async () => {
  const prompt = await toThisMac("signs", [{ id: "ap1" }, { id: "ap2", expiresInMs: 600_000 }]);
  expect(prompt.textContent).toContain("1 of 2 waiting");

  fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });
  await until(() => !screen.queryByRole("alertdialog")?.textContent?.includes("1 of 2"), "the next one to come up");
  expect(screen.getByRole("alertdialog").textContent, "the next one comes up").toContain("this Mac");
  fireEvent.click(within(screen.getByRole("alertdialog")).getByRole("button", { name: "Not now" }));
  await until(() => !screen.queryByRole("alertdialog"), "the prompt to go");
  expect(bed.mock.approvalAnswers).toEqual([]);

  // A reload brings back what is pending, over the page, and Deny sends a signed no.
  await bed.reload();
  await bed.pickHost();
  const again = await until(() => screen.queryByRole("alertdialog"), "the pending approval after a reload");
  fireEvent.click(within(again).getByRole("button", { name: "Deny" }));
  await status("Denied. Nothing changed.");
  expect(bed.mock.approvalAnswers[0]).toMatchObject({ approval_id: "ap1", approve: false, key_id: "k1" });
});

it("an app that cannot sign an approval says so in words, and nothing is answered", async () => {
  const prompt = await toThisMac("refuses", [{ id: "ap1" }]);
  fireEvent.click(within(prompt).getByRole("button", { name: "Approve" }));
  await until(() => within(prompt).queryByRole("alert"), "the refusal in words");
  expect(within(prompt).getByRole("button", { name: "Approve" }).hasAttribute("disabled"), "the buttons come back for another try").toBe(false);
  expect(bed.mock.approvalAnswers).toEqual([]);
});

// The prompt stays up until the key answers, so signing never settles here.
it.each([
  ["Mac", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko)", "Waiting for Touch ID."],
  ["phone", "Mozilla/5.0 (Linux; Android 15; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Mobile Safari/537.36", "Waiting for your fingerprint or passkey."],
] as const)("while the key is asked on a %s, an approval says its waiting line", async (device, agent, says) => {
  Object.defineProperty(navigator, "userAgent", { value: agent, configurable: true });
  const prompt = await toThisMac("hangs", [{ id: "ap1" }]);
  fireEvent.click(within(prompt).getByRole("button", { name: "Approve" }));
  await until(() => within(prompt).queryByRole("status")?.textContent === says && true, `"${says}"`);
  if (device === "Mac") expect(prompt.textContent).not.toMatch(/fingerprint|\bphone\b/i);
});

async function answerSudo(button: "Approve" | "Deny") {
  const prompt = await toThisMac("signs", [{ id: "ap1", kind: "sudo", what: "Run as root on this Mac for kai: sudo true" }]);
  fireEvent.click(within(prompt).getByRole("button", { name: button }));
  await until(() => !screen.queryByRole("alertdialog"), "the prompt to go");
}

it("a sudo approval signs its approve challenge on Approve, so the answer is signed and not claimed", async () => {
  await answerSudo("Approve");
  expect(scope.challenges).toEqual(["APPROVE-CHALLENGE"]);
});

it("a sudo approval signs the deny challenge on Deny", async () => {
  await answerSudo("Deny");
  expect(scope.challenges).toEqual(["AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"]);
});
