import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { GOLDEN_FILE, buildGoldens } from "../testing/menu-goldens";

// The daemon's Go port is held to this file, so a change to choices.ts that does not
// regenerate it fails here and not in the daemon (COI-5892).
it("matches the goldens the daemon's menu reader is tested against", () => {
  const root = resolve(import.meta.dirname, "../../..");
  const written = JSON.parse(readFileSync(resolve(root, GOLDEN_FILE), "utf8"));
  expect(JSON.parse(JSON.stringify(buildGoldens(root)))).toEqual(written);
}, 20_000);
