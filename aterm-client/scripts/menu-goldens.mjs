// Writes aterm/testdata/menu-goldens.json, which the daemon's Go port of choices.ts is
// held to (COI-5892). Run from the repo root: node aterm-client/scripts/menu-goldens.mjs
import { writeFileSync } from "node:fs";
import { GOLDEN_FILE, buildGoldens } from "../src/testing/menu-goldens.ts";

const goldens = buildGoldens(".");
writeFileSync(GOLDEN_FILE, `${JSON.stringify(goldens, null, 1)}\n`);
console.log(`${Object.keys(goldens.screens).length} screens in ${GOLDEN_FILE}`);
