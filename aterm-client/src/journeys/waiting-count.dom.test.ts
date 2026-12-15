// COI-3342: the count names only seats that need Kai. 20 seats, 5 of them finished a turn
// she has not seen, 2 on a choice card and 1 with a page waiting: she is told 3.
import { afterEach, expect, it } from "vitest";
import { screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const filler = (n: number) => ({
  name: `eng-platform-seat-${n}`,
  role: "eng-platform",
  identity: `Seat-${n}`,
  seat: "claude",
  ready: true,
  bracketed_paste: true,
  kai_drafting: false,
  pending: 0,
  scene: "claude-idle",
});
const SEATS_20 = [{ ...filler(0), name: SEATS.imp.id, role: "frontend-eng", identity: SEATS.imp.name }, ...Array.from({ length: 19 }, (_, n) => filler(n + 1))];
const ask = (n: number) => ({
  type: "ask" as const,
  ask: { id: `ask-${n}`, session: `eng-platform-seat-${n}`, header: "Scope", question: "Merge it?", options: [{ label: "Yes", description: "" }, { label: "No", description: "" }], allow_other: false, multi: false },
});
const page = (waiting: boolean) => ({
  type: "artifact" as const,
  session: "eng-platform-seat-9",
  artifact: { id: "page-9", url: "https://claude.ai/artifact/abc", title: "Plan", waiting, standing: false, html: "" },
});
const output = (session: string, text: string) => bed.mock.push({ type: "output", session, data: Buffer.from(text, "utf8").toString("base64") });

it.each(["desktop", "phone"] as const)("names the 3 that need her among 20, and the title, badge and chip agree, on a %s", async (device) => {
  bed = await startBed({ device, sessions: SEATS_20 as never });
  let badge = 0;
  Object.assign(navigator, { setAppBadge: async (n: number) => void (badge = n), clearAppBadge: async () => void (badge = 0) });
  await bed.openSeat(SEATS.imp);
  // Five seats write, then go quiet: each finished a turn while she looked elsewhere.
  for (const n of [11, 12, 13, 14, 15]) output(`eng-platform-seat-${n}`, "Finished the task.\r\n");
  if (device === "desktop") await until(() => screen.queryAllByRole("tab", { name: /done, your turn/ })[0], "the finished seats", 12_000);
  else await new Promise((done) => setTimeout(done, 2500));
  expect(document.title, "finished seats are not waiting").toBe("Treehouse");
  expect(badge).toBe(0);

  bed.mock.push(ask(3));
  bed.mock.push(ask(4));
  bed.mock.push(page(true));
  await until(() => /^\(3\) /.test(document.title), "the title to say 3");
  await until(() => badge === 3, "the app badge to say 3");
  if (device === "phone") await until(() => /3/.test(document.querySelector(".elsewhere")?.textContent ?? ""), "the chip to say 3");

  bed.mock.push({ type: "artifact_update", session: "eng-platform-seat-9", artifact_id: "page-9", waiting: false });
  await until(() => /^\(2\) /.test(document.title), "the title to say 2");
  await until(() => badge === 2, "the app badge to say 2");
}, 30_000);
