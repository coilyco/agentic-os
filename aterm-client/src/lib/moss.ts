// Haircap moss (COI-4120): small star rosettes heaped in rounded clumps, lime on each
// crown and dark in the creases, laid out from a seed so every load grows the same moss.

export interface Star {
  x: number;
  y: number;
  r: number;
  turn: number;
  spokes: number;
  /** Which of the six greens, 0 the darkest. */
  tone: number;
  /** Shows the dark stem under it. */
  stem: boolean;
}

/** Six flat greens, darkest first. */
export type MossPalette = readonly [string, string, string, string, string, string];

/** Above this the edge is ragged and the terminal shows through. Below it is solid. */
export const ROOT = 28;
const COLUMN = 34;
const ROW = 20;
const REACH = 4;

/** A number in 0..1 that depends only on where it is asked for, never on how often. */
function at(seed: number, a: number, b: number): number {
  let t = (Math.imul(a + 0x3b9, 0x27d4eb2d) ^ Math.imul(b + 0x1f1, 0x165667b1) ^ seed) >>> 0;
  t = Math.imul(t ^ (t >>> 15), t | 1);
  t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
  return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
}

/** Value noise, smooth between whole steps. */
function noise(seed: number, x: number, y: number): number {
  const [left, top] = [Math.floor(x), Math.floor(y)];
  const ease = (n: number) => n * n * (3 - 2 * n);
  const [u, v] = [ease(x - left), ease(y - top)];
  const mix = (a: number, b: number, t: number) => a + (b - a) * t;
  return mix(mix(at(seed, left, top), at(seed, left + 1, top), u), mix(at(seed, left, top + 1), at(seed, left + 1, top + 1), u), v);
}

/** How high in its clump a star sits to take each lighter green, lit or shaded. */
// The next row covers each clump's lower part, so the shade starts above its middle.
const LIT = [-0.35, -0.05, 0.25, 0.55];
const SHADED = [-0.3, 0.15, 0.65];

/** Clumps back to front, each darkest star first. A larger box only adds stars. */
export function mossStars(width: number, height: number, seed: number): Star[] {
  const stars: Star[] = [];
  for (let row = 0; row * ROW < height; row++) {
    for (let column = -1; column * COLUMN < width + COLUMN; column++) {
      const pick = (n: number, i = 0) => at(seed + n + i * 31, column, row);
      const rx = 18 + pick(1) * 15;
      const ry = rx * 0.78;
      const cx = column * COLUMN + (row % 2) * (COLUMN / 2) + (pick(2) - 0.5) * 24;
      const mound = Math.min(1, Math.max(0, (noise(seed + 9, cx / 52, row / 2) - 0.5) * 2 + 0.5));
      // Measured from the clump's own crown, so no star is cut by the top.
      const loose = row === 0 ? pick(3) * 3 : (pick(3) - 0.35) * 20;
      const cy = ry + REACH + row * ROW + mound * 15 + loose;
      // Whole patches catch the light together.
      const lit = noise(seed + 5, cx / 75, row / 3.5) + (pick(4) - 0.5) * 0.5 > 0.4;
      const [steps, floor] = lit ? [LIT, 1] : [SHADED, 0];
      // The top row is thicker, so no pinholes show along the edge.
      const thick = row === 0 ? 2.3 : 3.6;
      const clump: Star[] = [];
      for (let i = 0; i < Math.round((rx * ry) / thick); i++) {
        const [angle, far] = [pick(5, i) * Math.PI * 2, Math.sqrt(pick(6, i))];
        const dy = Math.sin(angle) * far;
        const up = -dy + (pick(7, i) - 0.5) * 0.5;
        clump.push({
          x: cx + Math.cos(angle) * far * rx,
          y: cy + dy * ry,
          r: 2.7 + pick(8, i) * 1.5,
          turn: pick(9, i) * Math.PI,
          spokes: 5 + Math.floor(pick(10, i) * 2),
          tone: floor + steps.filter((step) => up > step).length,
          stem: row === 0 && pick(11, i) < 0.05,
        });
      }
      stars.push(...clump.sort((a, b) => a.tone - b.tone));
    }
  }
  return stars;
}

/** Draws the moss into a canvas sized to the box it was asked for. */
export function paintMoss(canvas: HTMLCanvasElement, width: number, height: number, seed: number, colors: MossPalette, scale: number): void {
  canvas.width = Math.round(width * scale);
  canvas.height = Math.round(height * scale);
  canvas.style.width = `${width}px`;
  canvas.style.height = `${height}px`;
  const ctx = canvas.getContext("2d");
  if (!ctx) return;
  ctx.scale(scale, scale);
  ctx.lineCap = "round";
  // Ragged, so the solid ground never shows as a ruled line between two low clumps.
  ctx.fillStyle = colors[2];
  ctx.beginPath();
  ctx.moveTo(0, height);
  for (let x = 0; x <= width + 4; x += 4) ctx.lineTo(x, ROOT + at(seed + 3, x / 4, 0) * 7);
  ctx.lineTo(width, height);
  ctx.fill();
  // One path per run of a colour, so thousands of stars take a few hundred strokes.
  let tone = -1;
  const flush = () => {
    if (tone < 0) return;
    ctx.strokeStyle = colors[tone]!;
    ctx.stroke();
  };
  for (const s of mossStars(width, height, seed)) {
    if (s.tone !== tone || s.stem) {
      flush();
      if (s.stem) {
        ctx.strokeStyle = colors[0];
        ctx.lineWidth = 1;
        ctx.beginPath();
        ctx.moveTo(s.x, s.y);
        ctx.lineTo(s.x + 1, s.y + 7);
        ctx.stroke();
      }
      tone = s.tone;
      ctx.lineWidth = 1.1;
      ctx.beginPath();
    }
    for (let spoke = 0; spoke < s.spokes; spoke++) {
      const angle = s.turn + (spoke * Math.PI * 2) / s.spokes;
      ctx.moveTo(s.x, s.y);
      ctx.lineTo(s.x + Math.cos(angle) * s.r, s.y + Math.sin(angle) * s.r * 0.85);
    }
  }
  flush();
}
