// The geometry of a vine (COI-3898): a stem that wanders a little and sparse leaves at
// uneven spacing, from a seed, so each edge differs and a redraw is the same vine.

export interface Leaf {
  d: string;
  transform: string;
  /** How far along the stem the leaf sits, so it buds as the growing tip passes. */
  at: number;
}

export interface Vine {
  stem: string;
  leaves: Leaf[];
  /** Thin curls off the stem, drawn in the stem's colour. */
  tendrils: string[];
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

const CENTRE = 12;
/** How far the stem strays from the line, and how far a leaf reaches from the stem. */
export const SWAY = 2.6;
export const REACH = 13;

// The stem down `height` and its leaves. `end` puts every leaf on the right, for an edge
// with text on its left that a leaf must not cover.
export function vinePath(seed: number, height: number, sides: "both" | "end" = "both"): Vine {
  const next = random(seed);
  const phase = next() * Math.PI * 2;
  const period = 70 + next() * 50;
  const xAt = (y: number) => CENTRE + Math.sin(y / period + phase) * SWAY * (0.6 + 0.4 * Math.sin(y / (period * 2.7)));

  const step = 16;
  const points: [number, number][] = [];
  for (let y = 0; y <= height + step; y += step) points.push([xAt(y), Math.min(y, height)]);
  let stem = `M${fmt(points[0]![0])} 0`;
  for (let i = 1; i < points.length; i++) {
    const [x0, y0] = points[i - 1]!;
    const [x1, y1] = points[i]!;
    stem += ` Q${fmt(x0)} ${fmt((y0 + y1) / 2)} ${fmt((x0 + x1) / 2)} ${fmt((y0 + y1) / 2)}`;
  }

  const leaves: Leaf[] = [];
  let right = next() < 0.5;
  for (let y = 8 + next() * 14; y < height - 8; y += 14 + next() * 18) {
    if (sides === "end") right = true;
    else right = next() < 0.8 ? !right : right;
    const length = 8 + next() * (REACH - SWAY - 8);
    const width = 4 + next() * 1.8;
    // Leaves point up and out, as they do on a climbing stem.
    const tilt = 35 + next() * 25;
    const angle = right ? -tilt : 180 + tilt;
    leaves.push({ d: leafShape(length, width), transform: `translate(${fmt(xAt(y))} ${fmt(y)}) rotate(${fmt(angle)})`, at: Math.round(y) });
    // Now and then a second leaf opposite, so the rhythm is not a strict zigzag.
    if (sides === "both" && next() < 0.45) {
      const opposite = right ? 180 + tilt * 0.8 : -tilt * 0.8;
      leaves.push({ d: leafShape(length * 0.8, width * 0.85), transform: `translate(${fmt(xAt(y + 3))} ${fmt(y + 3)}) rotate(${fmt(opposite)})`, at: Math.round(y + 3) });
    }
  }
  // A curl every so often, toward the side with room, so it reads as a climbing vine.
  const tendrils: string[] = [];
  for (let y = 36 + next() * 40; y < height - 30; y += 60 + next() * 60) {
    const out = sides === "end" || next() < 0.5 ? 1 : -1;
    const x = xAt(y);
    const r = 2.2 + next() * 1.2;
    tendrils.push(`M${fmt(x)} ${fmt(y)} q${fmt(out * 4)} -2 ${fmt(out * 6)} -6 a${fmt(r)} ${fmt(r)} 0 1 ${out > 0 ? 0 : 1} ${fmt(-out * r)} ${fmt(-r)}`);
  }
  return { stem, leaves, tendrils };
}

/** An almond leaf from its base at the origin, pointing along +x. */
function leafShape(length: number, width: number): string {
  return `M0 0 Q${fmt(length * 0.45)} ${fmt(-width)} ${fmt(length)} 0 Q${fmt(length * 0.45)} ${fmt(width)} 0 0Z`;
}

const fmt = (n: number) => String(Math.round(n * 10) / 10);
