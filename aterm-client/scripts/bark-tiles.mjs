// Draws the sidebar bark tiles into src/assets/bark. Seeded, so a rerun changes nothing.
// Run from aterm-client: node scripts/bark-tiles.mjs
import { mkdirSync, writeFileSync } from "node:fs";

// Black and warm tan, see-through, over the sidebar's colour. Paper takes a fainter file.
const DARK = "#000";
const LIT = "#c8925a";
const W = 240;
const H = 360;
// Opacity share a light file keeps, so sidebar text holds 4.5:1 on every pixel.
const PAPER = { "fine-grain": 0.35, "deep-furrows": 0.22, faint: 0.35 };

function random(seed) {
  let t = seed >>> 0;
  return () => {
    t = (t + 0x6d2b79f5) >>> 0;
    let n = Math.imul(t ^ (t >>> 15), t | 1);
    n ^= n + Math.imul(n ^ (n >>> 7), n | 61);
    return ((n ^ (n >>> 14)) >>> 0) / 4294967296;
  };
}

const n = (value) => Math.round(value);

/** A shape crossing an edge is drawn again on the far side, so the tile is seamless. */
function wrapped(x, y, half, length, draw) {
  const xs = [0, x - half < 0 ? W : 0, x + half > W ? -W : 0];
  const ys = [0, y + length > H ? -H : 0];
  let d = "";
  for (const dx of new Set(xs)) for (const dy of new Set(ys)) d += draw(n(x + dx), n(y + dy));
  return d;
}

/** A pointed sliver, the shape of one crack or one lit flake. */
function slivers(rand, count, { wide, long, lean = 3 }) {
  let d = "";
  // One per grid cell, jittered, so no bare patch repeats down the sidebar.
  const columns = Math.round(Math.sqrt((count * W * long[1]) / H));
  const rows = Math.ceil(count / columns);
  for (let i = 0; i < columns * rows; i++) {
    const x = ((i % columns) + rand()) * (W / columns);
    const y = (Math.floor(i / columns) + rand()) * (H / rows);
    const w = wide[0] + rand() * (wide[1] - wide[0]);
    const l = n(long[0] + rand() * (long[1] - long[0]));
    const tilt = n((rand() - 0.5) * lean * 2);
    d += wrapped(x, y, w + lean, l, (px, py) => `M${px} ${py}q${n(w) || 1} ${n(l / 2)} ${tilt} ${l}q${-(n(w) || 1)} ${-n(l / 2)} ${-tilt} ${-l}z`);
  }
  return d;
}

/** Wandering furrows with a lit flank. Cross cracks cut the ridges into plates. */
function furrows(rand, count) {
  const STEP = 24;
  const lines = Array.from({ length: count }, (_, i) => {
    const x = ((i + 0.5 + (rand() - 0.5) * 0.5) * W) / count;
    const waves = [1, 2, 5].map((k, at) => ({ k, size: [9, 5, 2.5][at] * (0.5 + rand()), phase: rand() * Math.PI * 2 }));
    const swell = { k: 2 + Math.floor(rand() * 3), phase: rand() * Math.PI * 2 };
    return {
      // Whole numbers of waves per tile, so the top meets the bottom.
      at: (y) => waves.reduce((sum, w) => sum + w.size * Math.sin((2 * Math.PI * w.k * y) / H + w.phase), x),
      wide: (y) => 3.5 + 2.5 * Math.sin((2 * Math.PI * swell.k * y) / H + swell.phase),
    };
  });
  const ys = Array.from({ length: H / STEP + 1 }, (_, i) => i * STEP);
  const band = (left, right) => {
    const xs = ys.flatMap((y) => [left(y), right(y)]);
    let d = "";
    for (const dx of [-W, 0, W]) {
      if (Math.max(...xs) + dx < 0 || Math.min(...xs) + dx > W) continue;
      d += `M${ys.map((y) => `${n(left(y) + dx)} ${y}`).join(" ")} ${[...ys].reverse().map((y) => `${n(right(y) + dx)} ${y}`).join(" ")}z`;
    }
    return d;
  };
  let deep = "";
  let lit = "";
  let cracks = "";
  lines.forEach((line, i) => {
    deep += band((y) => line.at(y) - line.wide(y), (y) => line.at(y) + line.wide(y));
    lit += band((y) => line.at(y) + line.wide(y), (y) => line.at(y) + line.wide(y) * 2 + 4);
    const next = i + 1 < lines.length ? lines[i + 1].at : (y) => lines[0].at(y) + W;
    for (let j = 0; j < 3; j++) {
      const y = ((j + rand()) * H) / 3;
      const from = line.at(y) + 3;
      const span = (next(y) - from) * (0.5 + rand() * 0.5);
      const drop = (rand() - 0.5) * 12;
      cracks += wrapped(from + span / 2, y, span / 2, 8, (px, py) => `M${n(px - span / 2)} ${py}l${n(span / 2)} ${n(drop / 2 - 2)} ${n(span / 2)} ${n(drop / 2 + 2)} ${-n(span / 2)} ${-n(drop / 2 - 3)}z`);
    }
  });
  return { deep, lit, cracks };
}

const path = (fill, opacity, d) => `<path fill="${fill}" fill-opacity="${opacity}" d="${d}"/>`;
const svg = (body) => `<svg xmlns="http://www.w3.org/2000/svg" width="${W}" height="${H}" viewBox="0 0 ${W} ${H}">${body}</svg>\n`;

const fine = random(4101);
const deep = furrows(random(4210), 6);
const flakes = random(4233);
const faint = random(4307);

const tiles = {
  "fine-grain": svg(path(LIT, 0.11, slivers(fine, 120, { wide: [2, 5], long: [18, 60] })) + path(DARK, 0.16, slivers(fine, 90, { wide: [1.5, 4], long: [14, 48] }))),
  "deep-furrows": svg(
    path(LIT, 0.07, slivers(flakes, 70, { wide: [3, 7], long: [16, 44] })) + path(LIT, 0.14, deep.lit) + path(DARK, 0.22, deep.deep) + path(DARK, 0.16, deep.cracks),
  ),
  faint: svg(path(LIT, 0.055, slivers(faint, 40, { wide: [4, 9], long: [50, 130], lean: 8 })) + path(DARK, 0.09, slivers(faint, 30, { wide: [2, 5], long: [40, 100], lean: 8 }))),
};

const out = new URL("../src/assets/bark/", import.meta.url);
mkdirSync(out, { recursive: true });
for (const [name, text] of Object.entries(tiles)) {
  const paper = text.replace(/fill-opacity="([\d.]+)"/g, (_, alpha) => `fill-opacity="${+(alpha * PAPER[name]).toFixed(3)}"`);
  for (const [file, body] of [[`${name}.svg`, text], [`${name}-light.svg`, paper]]) {
    writeFileSync(new URL(file, out), body);
    console.log(file, Buffer.byteLength(body), "bytes");
  }
}
