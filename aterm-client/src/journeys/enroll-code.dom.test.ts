// The enrollment code field (COI-3980). The terminal prints `abcd-2345`.
// In capitals with no dash, or as printed, the field shows the printed form.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  await bed.stop();
  delete (window as unknown as { __TAURI__?: object }).__TAURI__;
});

/** The app's key plugin, as a page sees it: no key until the code sets one up. */
function keyPlugin(enrolled = false): void {
  let done = enrolled;
  (window as unknown as { __TAURI__: unknown }).__TAURI__ = {
    core: {
      invoke: async (command: string) => {
        if (!command.startsWith("plugin:devicekey|")) return null;
        if (command.endsWith("status")) return { enrolled: done, key_id: done ? "k1" : null, biometric: "ready" };
        if (command.endsWith("enroll")) {
          done = true;
          return { key_id: "k1", public_key: "PUB", attestation: ["CERT"] };
        }
        return { key_id: "k1", signature: "SIG" };
      },
    },
  };
}

const field = () => screen.queryAllByRole("textbox", { name: "Enrollment code" })[0] as HTMLInputElement | undefined;
/** What a keyboard does: each character lands in the field, and the field reports it. */
function type(input: HTMLInputElement, characters: string): void {
  for (const character of characters) {
    input.value += character;
    fireEvent.input(input);
  }
}

async function open(): Promise<HTMLInputElement> {
  bed = await startBed({ lock: true });
  keyPlugin();
  await bed.openSeat(SEATS.imp);
  return until(field, "the enrollment code field");
}

it.each([
  ["ABCD2345", "capitals", "abcd-23"],
  ["abcd-2345", "printed", "abcd-2"],
] as const)("shows a code typed as %s (%s) as abcd-2345 and enrolls this phone", async (typed, _name, partial) => {
  const input = await open();
  expect(input.getAttribute("placeholder"), "the placeholder shows the printed shape").toBe("abcd-2345");
  expect(input.getAttribute("autocapitalize"), "a phone keyboard does not start in capitals").toBe("none");
  const submit = () => screen.queryAllByRole("button", { name: "Set up key" })[0] as HTMLButtonElement;

  type(input, typed.slice(0, 6));
  expect(input.value).toBe(partial);
  expect(submit().disabled, "a short code never spends one of the daemon's tries").toBe(true);
  type(input, typed.slice(6));
  expect(input.value).toBe("abcd-2345");

  fireEvent.keyDown(input, { key: "Enter" });
  fireEvent.submit(input.form ?? input);
  await until(() => bed.mock.enrollCodes.length > 0, "the code to be sent");
  expect(bed.mock.enrollCodes, "the client sends the printed form").toEqual(["abcd-2345"]);
});

it("takes a dash the person typed with Backspace, and lands a pasted code with spaces whole", async () => {
  const input = await open();
  type(input, "abcd-");
  expect(input.value).toBe("abcd-");
  input.value = "abcd";
  fireEvent.input(input);
  expect(input.value).toBe("abcd");
  input.value = " AbCd 2345 ";
  fireEvent.input(input);
  expect(input.value).toBe("abcd-2345");
});
