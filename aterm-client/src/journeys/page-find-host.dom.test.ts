// A page link no machine named asks each machine whether it keeps the page (COI-5509).
// A locked machine is told apart from a silent one and from one that said no (COI-6420).
import { afterEach, expect, it } from "vitest";
import { startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const PAGE = `pg_${"b".repeat(20)}`;

async function ask(options: Parameters<typeof startBed>[0]) {
  bed = await startBed(options);
  await bed.load();
  const { app, findPageHost } = await import("../lib/app.svelte");
  await until(() => app.hosts.some((host) => host.kind === "daemon" && host.status.kind === "online"), "the machine to be online");
  return { label: app.hosts.find((host) => host.kind === "daemon")!.label, answer: await findPageHost(PAGE) };
}

it("lists a machine that refused for want of a passkey as locked, not silent", async () => {
  const { label, answer } = await ask({ pageFindRefusal: "passkey_required" });
  expect(answer).toMatchObject({ found: null, silent: [], locked: [label], answered: 0 });
});

it("counts a machine that answered it does not keep the page, and lists no one as silent", async () => {
  const { answer } = await ask({});
  expect(answer).toMatchObject({ found: null, silent: [], locked: [], answered: 1 });
});
