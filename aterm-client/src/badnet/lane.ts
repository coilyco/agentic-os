// The bad-network lane (COI-5890): the real app in jsdom against a real daemon, with the
// link between them made bad on purpose. Run it with `just aterm-client-badnet`, which
// builds the daemon and sets the environment below. Plain `pnpm test` never runs it.
import fs from "node:fs";
import path from "node:path";
import { afterAll, describe, expect, it } from "vitest";
import { startBedAt } from "../journeys/bed.ts";
import { type Ctx, type Row, answerCard, dropAndRecover, openSeat, pageSeats, readTranscript, recoverTranscript, sendText, watchFalseUnsent } from "./journeys.ts";
import { CONDITIONS, Link } from "./link.ts";
import { Rig } from "./rig.ts";

const bin = process.env.ATERM_BADNET_BIN ?? "";
const out = process.env.ATERM_BADNET_OUT ?? path.resolve("badnet-out");
const budgetMs = Number(process.env.ATERM_BADNET_BUDGET_S ?? 30) * 1000;
const capMs = Number(process.env.ATERM_BADNET_CAP_S ?? 150) * 1000;

/** A drop, then the link back as it was. A switch has no end: the old path is gone. */
const DROPS: Record<string, number> = { "outage-10": 10, "outage-30": 30, "outage-60": 60, switch: 0, "switch-reset": 0 };
const ALL = [...Object.keys(CONDITIONS), ...Object.keys(DROPS)];
const asked = (process.env.ATERM_BADNET_CONDITIONS ?? "all").split(",").filter(Boolean);
const conditions = asked.includes("all") ? ALL : asked;
for (const name of conditions) if (!ALL.includes(name)) throw new Error(`unknown condition ${name}, the lane has: ${ALL.join(", ")}`);

// Reported bugs the lane reproduces: red until fixed, never failing a clean run.
const KNOWN: Record<string, string> = {};

const rows: Row[] = [];

afterAll(() => {
  fs.mkdirSync(out, { recursive: true });
  fs.writeFileSync(path.join(out, "results-latest.json"), `${JSON.stringify(rows, null, 2)}\n`);
});

describe.skipIf(!bin)("the bad-network lane", () => {
  for (const name of conditions) {
    it(
      name,
      async () => {
        const rig = await Rig.start(bin);
        const link = new Link(rig.port);
        const mine: Row[] = [];
        let bed: Awaited<ReturnType<typeof startBedAt>> | undefined;
        try {
          await rig.spawnSeats();
          await link.start();
          if (CONDITIONS[name]) link.set(CONDITIONS[name]);
          bed = await startBedAt(`http://127.0.0.1:${link.port}`, "desktop", budgetMs);
          const ctx: Ctx = { bed, rig, link, condition: name, budgetMs, rows: mine, states: [] };
          const opened = await openSeat(ctx);
          const watch = watchFalseUnsent(ctx);
          if (opened) {
            await readTranscript(ctx);
            if (name in DROPS) {
              await dropAndRecover(ctx, name, DROPS[name]!, capMs);
              await recoverTranscript(ctx);
            } else {
              await sendText(ctx, `bad link words ${name}`);
              await answerCard(ctx);
              await pageSeats(ctx);
            }
          }
          watch();
        } finally {
          rows.push(...mine);
          await bed?.stop().catch(() => {});
          await link.stop();
          fs.mkdirSync(out, { recursive: true });
          fs.writeFileSync(path.join(out, `daemon-${name}.log`), rig.daemonLog());
          await rig.stop();
        }
        // The clean link must pass every journey that is not a reported quirk.
        if (name === "clean") expect(mine.filter((row) => !row.ok && !(row.journey in KNOWN)).map((row) => row.journey)).toEqual([]);
      },
      30 * 60_000,
    );
  }
});
