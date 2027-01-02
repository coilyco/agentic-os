// COI-6296: a failed launch and an unreachable host each carry a Retry beside the reason.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const FAILED = "sysadmin-access-turtle-ox-kt21";
const row = () => document.querySelector<HTMLElement>(`section.overview li[data-seat="${FAILED}"]`);
const retry = () => row()?.querySelector<HTMLButtonElement>("button.retry") ?? null;

async function toMockHost(device: "desktop" | "phone"): Promise<void> {
  bed = await startBed({ device });
  await bed.load();
  fireEvent.click(await until(() => screen.queryAllByRole("tab", { name: /^Mock host/ })[0] ?? screen.queryAllByRole("button", { name: /^Mock host/ })[0], "the Mock host"));
  await until(row, "the failed launch's row");
}

it.each(["desktop", "phone"] as const)("a failed launch shows its reason with Retry, which says it is working, fails again with the new reason, then starts the seat, on a %s", async (device) => {
  await toMockHost(device);
  expect(row()!.textContent).toContain("goose did not start. Exit 4");
  expect(retry()!.textContent).toBe("Retry");

  fireEvent.click(retry()!);
  await until(() => retry()?.textContent === "Retrying" && retry()!.disabled, "the working state");

  await until(() => row()?.textContent?.includes("did not start again"), "the new reason", 6000);
  expect(retry()!.textContent, "Retry is offered again").toBe("Retry");
  expect(retry()!.disabled).toBe(false);

  fireEvent.click(retry()!);
  await until(() => retry()?.textContent === "Retrying", "the working state again");
  await until(() => row() === null, "the failed row to go once the seat starts", 6000);
  expect(document.querySelectorAll("section.overview button.retry"), "no Retry is left").toHaveLength(0);
}, 30_000);

it("an unreachable host in the picker carries Retry, which says it is checking and keeps the reason", async () => {
  bed = await startBed({ device: "desktop" });
  await bed.load();
  const { app } = await import("../lib/app.svelte");
  app.hosts.push({ id: "saved:wss://dead.invalid:1/", label: "Dead-Ox", address: "wss://dead.invalid:1/", kind: "daemon", status: { kind: "unreachable", reason: "Nothing answered.", layer: "network" } });
  await bed.unfold();
  // The picker page also offers Retry for a silent host, so take the one beside the row.
  const beside = (name: string) => document.querySelector<HTMLButtonElement>(`#start-body button.repair[aria-label="${name}"]`);
  const retryButton = await until(() => beside("Retry Dead-Ox"), "Retry beside the host");
  // A dead name fails fast, so the checking state is caught as it is drawn.
  let sawChecking = false;
  const watch = new MutationObserver(() => void (sawChecking ||= !!beside("Checking Dead-Ox")?.disabled));
  watch.observe(document.body, { subtree: true, childList: true, attributes: true });
  fireEvent.click(retryButton);
  await until(() => sawChecking && beside("Retry Dead-Ox"), "the checking state, then Retry again once the host still does not answer", 15_000);
  watch.disconnect();
  expect(app.hosts.find((host) => host.label === "Dead-Ox")?.status.kind).toBe("unreachable");
}, 40_000);
