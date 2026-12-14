// Draws the sidebar bark tile into src/assets/bark. Seeded, so a rerun changes nothing.
// Run from aterm-client: node scripts/bark-tiles.mjs
import { mkdirSync, writeFileSync } from "node:fs";

// Black and warm tan, see-through, over the sidebar's colour. Paper takes a fainter file.
const DARK = "#000";
const LIT = "#c8925a";
const W = 240;
const H = 360;
// Opacity share a light file keeps, so sidebar text holds 4.5:1 on every pixel.
const PAPER = 0.35;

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

const path = (fill, opacity, d) => `<path fill="${fill}" fill-opacity="${opacity}" d="${d}"/>`;
const svg = (body) => `<svg xmlns="http://www.w3.org/2000/svg" width="${W}" height="${H}" viewBox="0 0 ${W} ${H}">${body}</svg>\n`;

const fine = random(4101);
const tile = svg(path(LIT, 0.11, slivers(fine, 120, { wide: [2, 5], long: [18, 60] })) + path(DARK, 0.16, slivers(fine, 90, { wide: [1.5, 4], long: [14, 48] })));
const paper = tile.replace(/fill-opacity="([\d.]+)"/g, (_, alpha) => `fill-opacity="${+(alpha * PAPER).toFixed(3)}"`);

const out = new URL("../src/assets/bark/", import.meta.url);
mkdirSync(out, { recursive: true });
for (const [file, body] of [["bark.svg", tile], ["bark-light.svg", paper]]) {
  writeFileSync(new URL(file, out), body);
  console.log(file, Buffer.byteLength(body), "bytes");
}
