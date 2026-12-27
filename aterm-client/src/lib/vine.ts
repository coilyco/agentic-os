// The vine, grown from a seed: Kai's pick, two pothos stems that hang.
// Drawn in a vertical frame: x runs across the line (+x is the `end` side), y along it.

/** What grows at each node. Moss (COI-4120) and the canopy (COI-4122) bring their own. */
export interface Species {
  /** The leaf base, 1 a pothos heart and 0 a jasmine wedge. */
  cord: number;
  internode: [number, number];
  leaf: [number, number];
  /** How far leaf sizes spread, as a log-normal sigma. */
  spread: number;
  edgeOn: number;
  marble: number;
  opposite: number;
  /** Degrees a leaf leans from straight out toward the growing tip. */
  tilt: [number, number];
  petiole: number;
  sway: number;
  twine: number;
  twineWave: number;
  stemWidth: number;
  /** The share of the stem, at the tip, that is new growth. */
  newGrowth: number;
  lime: number;
  tendril: number;
  tipTendril: number;
  buds: number;
  rib: number;
}

export const POTHOS: Species = {
  cord: 1, internode: [15, 23], leaf: [9, 13], spread: 0.28, edgeOn: 0.15, marble: 0.85,
  opposite: 0.04, tilt: [38, 72], petiole: 0.38, sway: 3.4, twine: 0, twineWave: 60,
  stemWidth: 1.7, newGrowth: 0.12, lime: 0.45, tendril: 0, tipTendril: 0, buds: 0, rib: 0.25,
};

export const JASMINE: Species = {
  cord: 0, internode: [11, 16], leaf: [7, 11], spread: 0.14, edgeOn: 0.05, marble: 0,
  opposite: 0.92, tilt: [22, 48], petiole: 0.1, sway: 1.2, twine: 3.6, twineWave: 42,
  stemWidth: 1.4, newGrowth: 0.3, lime: 1, tendril: 0.18, tipTendril: 1, buds: 0.85, rib: 0.7,
};

/** Mix two species number by number, so "between the two" is a real place. */
export function blend(a: Species, b: Species, t: number): Species {
  const mix = (x: number, y: number) => x + (y - x) * t;
  const out = { ...a };
  for (const key of Object.keys(a) as (keyof Species)[]) {
    const x = a[key], y = b[key];
    (out as Record<string, unknown>)[key] = Array.isArray(x) ? x.map((v, i) => mix(v, (y as number[])[i]!)) : mix(x, y as number);
  }
  return out;
}

/** Halfway, the vine Kai picked on the COI-4140 gate. */
export const HALFWAY: Species = { ...blend(POTHOS, JASMINE, 0.5), cord: 0.6, twine: 0, sway: 2.6, opposite: 0.4, marble: 0.45 };

/** One stem: where it roots, how far along the line it grows, and what grows on it. */
export interface Strand {
  from: "start" | "end";
  reach?: number;
  /** Shifts the stem across the line, so two stems do not lie on one another. */
  offset?: number;
  thin?: number;
  species: Species;
}

/** Two pothos stems that hang. */
export const POTHOS_TRAIL: Strand[] = [
  { from: "start", species: POTHOS },
  { from: "start", reach: 0.7, offset: 1.4, thin: 0.8, species: POTHOS },
];

/** The look picked on the COI-4140 gate and the seed it was picked at. */
export const PICKED = { strands: POTHOS_TRAIL, seed: 4140 };

/** A spot's seed as the gate made it, so each spot draws the vine seen there: 1 the edge,
    2 the header rule, 3 the phone seat bar, 4 a sprig, 5 a row rule, 6 the right rail. */
export const spotSeed = (spot: number) => PICKED.seed * 31 + spot;

export interface Stroke {
  d: string;
  width: number;
  /** Where along the vine it starts and ends, 0 at the root and 1 at the tip. */
  from: number;
  to: number;
}

export interface Leaf {
  d: string;
  x: number;
  y: number;
  angle: number;
  length: number;
  rib: string | null;
  ribOpacity: number;
  marble: { d: string; width: number }[];
  /** 0 a grown leaf, 1 lime new growth. */
  young: number;
  /** 0 the leaf colour, 1 the deep one. */
  shade: number;
  at: number;
}

export interface Bud {
  cx: number;
  cy: number;
  rx: number;
  ry: number;
  angle: number;
}

export interface Vine {
  length: number;
  reach: number;
  reachStart: number;
  /** Stem runs that pass behind the line, drawn first and dimmer. */
  back: Stroke[];
  stems: Stroke[];
  petioles: (Stroke & { at: number })[];
  tendrils: { d: string; at: number }[];
  leaves: Leaf[];
  buds: Bud[];
}

export type Sides = "both" | "end" | "start";

export interface Grow {
  seed: number;
  length: number;
  sides?: Sides;
  /** How far a leaf may reach on the `end` side, and on the `start` side. */
  reach?: number;
  reachStart?: number;
  strands?: Strand[];
}

/** mulberry32, a small seeded generator, so the vine is stable across redraws. */
function random(seed: number): () => number {
  let state = seed >>> 0;
  return () => {
    state = (state + 0x6d2b79f5) >>> 0;
    let t = state;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

const TAU = Math.PI * 2;
const lerp = (a: number, b: number, t: number) => a + (b - a) * t;
const clamp = (v: number, a: number, b: number) => Math.max(a, Math.min(b, v));
const smooth = (a: number, b: number, x: number) => {
  const t = clamp((x - a) / (b - a), 0, 1);
  return t * t * (3 - 2 * t);
};
const fmt = (n: number) => String(Math.round(n * 10) / 10);
const pick = (next: () => number, [a, b]: [number, number]) => a + next() * (b - a);
function gauss(next: () => number): number {
  let u = 0;
  while (u === 0) u = next();
  return Math.sqrt(-2 * Math.log(u)) * Math.cos(TAU * next());
}

/** A leaf from its base at the origin along +x. One command list for both outlines,
    so `cord` morphs a heart into a wedge. `w` is the half-width. */
export function leafShape(l: number, w: number, cord: number, asym = 0): string {
  const P = (xj: number, xp: number, yj: number, yp: number, ww: number): [number, number] => [lerp(xj, xp, cord) * l, lerp(yj, yp, cord) * ww];
  const half = (ww: number) => [P(0.18, -0.16, 0.55, 0.9, ww), P(0.3, 0.05, 1.05, 1.15, ww), P(0.48, 0.34, 0.98, 1.0, ww), P(0.75, 0.66, 0.85, 0.82, ww), P(0.93, 0.9, 0.3, 0.2, ww)];
  const t = half(w * (1 + asym)), b = half(w * (1 - asym));
  const p = (q: [number, number], s: number) => `${fmt(q[0])} ${fmt(s * q[1])}`;
  return `M0 0C${p(t[0]!, -1)} ${p(t[1]!, -1)} ${p(t[2]!, -1)}C${p(t[3]!, -1)} ${p(t[4]!, -1)} ${fmt(l)} 0C${p(b[4]!, 1)} ${p(b[3]!, 1)} ${p(b[2]!, 1)}C${p(b[1]!, 1)} ${p(b[0]!, 1)} 0 0Z`;
}

function marbling(next: () => number, l: number, w: number): { d: string; width: number }[] {
  const out = [];
  const count = 1 + Math.floor(next() * 3);
  for (let i = 0; i < count; i++) {
    const side = next() < 0.5 ? -1 : 1;
    const k = [0.15 + next() * 0.5, 0.15 + next() * 0.5, 0.15 + next() * 0.4];
    const xs = [l * (0.12 + next() * 0.2), l * (0.42 + next() * 0.15), l * (0.68 + next() * 0.15)];
    const v = (j: number) => side * w * Math.sin((Math.PI * xs[j]!) / l) * k[j]!;
    out.push({ d: `M${fmt(xs[0]!)} ${fmt(v(0))}Q${fmt(xs[1]!)} ${fmt(v(1))} ${fmt(xs[2]!)} ${fmt(v(2))}`, width: 0.45 + next() * 0.6 });
  }
  return out;
}

/** A tendril, a short run that curls tighter as it goes. */
function curl(x: number, y: number, angle: number, length: number, turn: number): string {
  let a = angle, px = x, py = y, d = `M${fmt(x)} ${fmt(y)}`;
  const steps = 14, step = length / steps;
  for (let i = 0; i < steps; i++) {
    a += turn * (0.08 + 0.9 * (i / steps) ** 2);
    const s = step * (1 - i / (steps * 1.6));
    px += Math.cos(a) * s;
    py += Math.sin(a) * s;
    d += `L${fmt(px)} ${fmt(py)}`;
  }
  return d;
}

function growVine({ seed, length, sides = "both", reach = 13, reachStart = 11, strands = PICKED.strands }: Grow): Vine {
  const next = random(seed);
  const vine: Vine = { length, reach, reachStart, back: [], stems: [], petioles: [], tendrils: [], leaves: [], buds: [] };
  for (const strand of strands) growStrand(next, strand, length, sides, reach, reachStart, vine);
  return vine;
}

function growStrand(next: () => number, strand: Strand, length: number, sides: Sides, reach: number, reachStart: number, vine: Vine): void {
  const sp = strand.species;
  const L = length * (strand.reach ?? 1);
  const g = strand.from === "end" ? -1 : 1;
  const root = g > 0 ? 0 : length;
  const offset = strand.offset ?? 0;
  const stemWidth = sp.stemWidth * (strand.thin ?? 1);
  const ph1 = next() * TAU, ph2 = next() * TAU, ph3 = next() * TAU;
  const p1 = 40 + next() * 40, p2 = 110 + next() * 90;
  const wave = sp.twineWave * (0.85 + next() * 0.3);
  const xOf = (u: number) => offset + sp.sway * (0.6 * Math.sin(u / p1 + ph1) + 0.4 * Math.sin(u / p2 + ph2)) + sp.twine * Math.sin((TAU * u) / wave + ph3);
  const front = (u: number) => !sp.twine || Math.cos((TAU * u) / wave + ph3) >= 0;
  const at = (u: number): [number, number] => [xOf(u), root + g * u];
  const heading = (u: number) => {
    const a = at(Math.max(0, u - 1)), b = at(Math.min(L, u + 1));
    return Math.atan2(b[1] - a[1], b[0] - a[0]);
  };

  // The stem, cut behind the line and every 30px, so it tapers to the tip.
  interface Run { front: boolean; from: number; to: number; points: [number, number][] }
  let run = null as Run | null;
  const flush = () => {
    if (!run || run.points.length < 2) return;
    const d = "M" + run.points.map(([x, y]) => `${fmt(x)} ${fmt(y)}`).join("L");
    const width = stemWidth * (1 - (0.55 * (run.from + run.to)) / 2 / L);
    (run.front ? vine.stems : vine.back).push({ d, width, from: run.from / L, to: run.to / L });
  };
  let previous = 0;
  for (let u = 0; ; u = Math.min(L, u + 3)) {
    const f = front(u);
    if (!run || run.front !== f || u - run.from >= 30) {
      const last: [number, number] | undefined = run ? run.points[run.points.length - 1] : undefined;
      flush();
      run = { front: f, from: last ? previous : u, to: u, points: last ? [last] : [] };
    }
    run.points.push(at(u));
    run.to = u;
    previous = u;
    if (u >= L) break;
  }
  flush();

  const leaf = (u: number, s: number, lean = 0, fixedLength?: number, edgeOnly = false, young?: number) => {
    const zone = u / L;
    const tip = smooth(1 - sp.newGrowth, 1, zone);
    const node = at(u), h = heading(u);
    let out = h + Math.PI / 2;
    if (Math.sign(Math.cos(out)) !== s) out = h - Math.PI / 2;
    const tilt = ((pick(next, sp.tilt) + lean) * Math.PI) / 180;
    let angle = Math.atan2(Math.sin(out) * Math.cos(tilt) + Math.sin(h) * Math.sin(tilt), Math.cos(out) * Math.cos(tilt) + Math.cos(h) * Math.sin(tilt));
    let length = fixedLength ?? pick(next, sp.leaf) * Math.exp(sp.spread * gauss(next)) * (1 - 0.4 * tip);
    let stalk = length * sp.petiole;
    const edgeOn = edgeOnly || next() < sp.edgeOn;
    let w = length * lerp(0.26, 0.43, sp.cord) * (0.9 + next() * 0.2) * (edgeOn ? 0.28 : 1);
    const base = s * node[0];
    // A one-sided vine has text or a control across the line, so a hanging leaf turns
    // outward until its tip is at most 2px over.
    if (sides !== "both" && base + (stalk + length) * s * Math.cos(angle) < -2) {
      const c = clamp((-2 - base) / (stalk + length), -1, 1);
      angle = Math.atan2(Math.sign(Math.sin(angle)) * Math.sqrt(1 - c * c), s * c);
    }
    // Keep the leaf inside the room on its side, so it never reaches text.
    const room = s > 0 ? reach : reachStart;
    const extent = base + (stalk + length) * s * Math.cos(angle) + w * Math.abs(Math.sin(angle)) * 0.9;
    if (extent > room) {
      const k = Math.max(0.3, (room - base) / Math.max(0.1, extent - base));
      length *= k;
      stalk *= k;
      w *= k;
    }
    const bx = node[0] + Math.cos(angle) * stalk, by = node[1] + Math.sin(angle) * stalk;
    if (stalk > 0.8) {
      const cx = node[0] + Math.cos(out) * stalk * 0.7 + Math.cos(h) * stalk * 0.25;
      const cy = node[1] + Math.sin(out) * stalk * 0.7 + Math.sin(h) * stalk * 0.25;
      vine.petioles.push({ d: `M${fmt(node[0])} ${fmt(node[1])}Q${fmt(cx)} ${fmt(cy)} ${fmt(bx)} ${fmt(by)}`, width: Math.max(0.6, stemWidth * 0.45), from: zone, to: zone, at: zone });
    }
    vine.leaves.push({
      d: leafShape(length, w, sp.cord, (next() - 0.5) * 0.24),
      x: bx, y: by, angle: (angle * 180) / Math.PI, length,
      rib: edgeOn ? null : `M${fmt(length * 0.06)} 0Q${fmt(length * 0.45)} ${fmt((next() - 0.5) * w * 0.25)} ${fmt(length * 0.84)} 0`,
      ribOpacity: sp.rib,
      marble: !edgeOn && next() < sp.marble ? marbling(next, length, w) : [],
      young: young ?? tip * sp.lime,
      shade: next(),
      at: zone,
    });
  };

  let side = next() < 0.5 ? 1 : -1;
  const fixed = sides === "end" ? 1 : sides === "start" ? -1 : 0;
  for (let u = pick(next, sp.internode) * 0.5; u < L - 3; u += pick(next, sp.internode)) {
    const pair = next() < sp.opposite;
    side = next() < 0.85 ? -side : side;
    if (fixed) {
      leaf(u, fixed);
      if (pair) leaf(Math.min(L, u + 1.5), fixed, 22);
    } else {
      leaf(u, side);
      if (pair) leaf(u, -side);
    }
    if (next() < sp.tendril) {
      const node = at(u), s = fixed || -side;
      vine.tendrils.push({ d: curl(node[0], node[1], heading(u) - s * 0.9 * g, 7, s * g), at: u / L });
    }
  }

  // The tip: a curl and buds from the jasmine, a rolled new leaf from the pothos.
  const end = at(L), h = heading(L);
  if (next() < sp.tipTendril) vine.tendrils.push({ d: curl(end[0], end[1], h, 10, next() < 0.5 ? 1 : -1), at: 1 });
  if (next() < sp.buds) {
    const count = 2 + Math.floor(next() * 2);
    const node = at(Math.max(0, L - 5)), s = fixed || (next() < 0.5 ? 1 : -1);
    for (let i = 0; i < count; i++) {
      const a = h + s * (0.5 + i * 0.45);
      const r = 3 + next() * 2;
      const cx = node[0] + Math.cos(a) * r, cy = node[1] + Math.sin(a) * r;
      vine.petioles.push({ d: `M${fmt(node[0])} ${fmt(node[1])}L${fmt(cx)} ${fmt(cy)}`, width: 0.6, from: 0.97, to: 0.97, at: 0.97 });
      vine.buds.push({ cx, cy, rx: 1.6, ry: 1, angle: (a * 180) / Math.PI });
    }
  }
  if (sp.cord > 0.5) leaf(Math.max(0, L - 1), fixed || (next() < 0.5 ? 1 : -1), 30, 6, true, sp.lime);
}

const grown = new Map<string, Vine>();

/** Grow a vine once per seed, length, side and room, and keep it, so a scroll or a resize
    that lands on the same length draws without growing it again. */
export function grow(options: Grow): Vine {
  const key = [options.seed, Math.round(options.length), options.sides, options.reach, options.reachStart, options.strands ? JSON.stringify(options.strands) : ""].join("|");
  let vine = grown.get(key);
  if (!vine) {
    if (grown.size > 200) grown.clear();
    vine = growVine(options);
    grown.set(key, vine);
  }
  return vine;
}
