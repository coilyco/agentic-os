// COI-3437: a host added by its bare tailnet name is dialled on 443 (Tailscale Serve),
// and a name with a port keeps the port it was typed with.
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, screen, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const NAME = "mac.example.ts.net";

// The bed shuts every dial but its mock's, and throws on the others. The dial is the
// observation: a name that never resolves fails at once, so no status line outlasts it.
async function add(input: string): Promise<() => string[]> {
  bed = await startBed();
  const dialled: string[] = [];
  const Shut = globalThis.WebSocket;
  vi.stubGlobal(
    "WebSocket",
    class extends Shut {
      constructor(address: string | URL, protocols?: string | string[]) {
        dialled.push(String(address));
        super(address, protocols);
      }
    },
  );
  await bed.reload();
  fireEvent.input(await screen.findByLabelText("Add a host by its tailnet name"), { target: { value: input } });
  // The button is off until the field holds a name, and Svelte settles that a tick later.
  const button = await until(() => screen.queryByRole<HTMLButtonElement>("button", { name: "Add host" }), "Add host");
  await until(() => !button.disabled, "Add host to take a tap");
  fireEvent.click(button);
  const toName = () => dialled.filter((url) => url.includes(NAME));
  await expect.poll(() => toName().length, { message: "the added host is dialled" }).toBeGreaterThan(0);
  return toName;
}

const stored = () => JSON.parse(localStorage.getItem("aterm.hosts.v1") ?? "[]");

it("a bare tailnet name is saved on 443, and its daemon's own 7419 is tried beside it", async () => {
  const dialled = await add(NAME);
  // Both paths at once, since same-LAN drops were cut in Serve on 443 (COI-4031).
  await expect.poll(() => new Set(dialled()), { message: `dialled ${dialled().join(", ")}` }).toEqual(new Set([`wss://${NAME}/`, `wss://${NAME}:7419/`]));
  expect(stored()).toEqual([{ label: "mac", address: `wss://${NAME}/` }]);
});

it("a name typed with a port keeps that port", async () => {
  const dialled = await add(`${NAME}:7419`);
  expect(new Set(dialled()), `dialled ${dialled().join(", ")}`).toEqual(new Set([`wss://${NAME}:7419/`]));
  expect(stored()).toEqual([{ label: "mac", address: `wss://${NAME}:7419/` }]);
});
