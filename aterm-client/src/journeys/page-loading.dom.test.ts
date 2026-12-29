// A page opened from its address shows only a loading screen until it opens (COI-6366).
// Layout is not drawn here, so this holds the state the screen hangs on.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

declare const jsdom: { reconfigure(options: { url: string }): void };

let bed: Bed;
afterEach(() => bed.stop());

const PAGE = `pg_${"b".repeat(20)}`;
const kept = { id: PAGE, origin: "treehouse", title: "Stone bridge", url: "", html: "<p>bridge</p>", standing: true, waiting: false };
const shell = () => document.querySelector<HTMLElement>(".shell");
const waitScreen = () => document.querySelector<HTMLElement>(".wait");

it.each(["desktop", "phone"] as const)("on a %s: the page's address shows a loading screen over a hidden shell, then the page", async (device) => {
  bed = await startBed({ device, artifacts: true, pageStore: true });
  jsdom.reconfigure({ url: `${location.origin}/p/${PAGE}` });
  await bed.load();

  const loading = await until(waitScreen, "the loading screen");
  expect(loading.textContent).toMatch(/page/i);
  expect(shell()!.classList.contains("covered"), "the shell is hidden behind it").toBe(true);

  bed.mock.addArtifact(SEATS.imp.id, kept);
  await until(() => screen.queryByRole("dialog", { name: "Stone bridge" }), "the page to open");
  expect(waitScreen()).toBeNull();
  expect(shell()!.classList.contains("covered")).toBe(false);
});

it("Not now leaves the loading screen for the Treehouse", async () => {
  bed = await startBed({ artifacts: true, pageStore: true });
  jsdom.reconfigure({ url: `${location.origin}/p/${PAGE}` });
  await bed.load();
  await until(waitScreen, "the loading screen");

  fireEvent.click(screen.getByRole("button", { name: "Not now" }));
  await until(() => waitScreen() === null, "the loading screen to go");
  expect(shell()!.classList.contains("covered")).toBe(false);
});
