// Haircap moss (COI-4120): upright stems with a star of needles at each tip, dark
// underneath and lime on top, laid out from a seed so every load grows the same moss.

export interface Strand {
  x: number;
  /** Where the stem leaves the ground. The tip is `height` above it. */
  base: number;
  height: number;
  lean: number;
  /** 0 in shadow to 1 in light, shared by neighbours so the moss reads as clumps. */
  light: number;
  star: number;
  spokes: number;
  turn: number;
}

export interface MossPalette {
  deep: string;
  stem: string;
  leaf: string;
  tip: string;
  bright: string;
}

/** The ragged edge: how far below the canvas top the first row is rooted. */
export const ROOT = 21;
const COLUMN = 8;
const ROW = 8;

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

/** Back to front, each row over the last one's feet. A larger box only adds strands. */
export function mossStrands(width: number, height: number, seed: number): Strand[] {
  const strands: Strand[] = [];
  for (let row = 0; ROOT + row * ROW - 18 < height; row++) {
    for (let column = 0; column * COLUMN < width + COLUMN; column++) {
      const pick = (n: number) => at(seed + n, column, row);
      const mound = noise(seed + 9, (column * COLUMN) / 46, (row * ROW) / 34);
      const base = ROOT + row * ROW + (pick(2) - 0.5) * 7;
      const star = 3 + pick(6) * 2.4;
      strands.push({
        x: column * COLUMN + (row % 2) * (COLUMN / 2) + (pick(1) - 0.5) * 8,
        base,
        // Held under the canvas top, so the ragged edge is never cut flat.
        height: Math.min(base - star, 7 + mound * 11 + pick(3) * 5),
        lean: (pick(4) - 0.5) * 7,
        light: Math.min(1, Math.max(0, mound * 1.7 - 0.4 + (pick(5) - 0.5) * 0.4)),
        star,
        spokes: 6 + Math.floor(pick(7) * 3),
        turn: pick(8) * Math.PI,
      });
    }
  }
  return strands;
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
  // The ground under the stems, its top kept below the first row's tips.
  ctx.fillStyle = colors.deep;
  ctx.beginPath();
  ctx.moveTo(0, height);
  for (let x = 0; x <= width + 8; x += 8) ctx.lineTo(x, ROOT - 3 - noise(seed + 3, x / 30, 0) * 5);
  ctx.lineTo(width, height);
  ctx.fill();
  const line = (color: string, thick: number, x1: number, y1: number, x2: number, y2: number) => {
    ctx.strokeStyle = color;
    ctx.lineWidth = thick;
    ctx.beginPath();
    ctx.moveTo(x1, y1);
    ctx.lineTo(x2, y2);
    ctx.stroke();
  };
  for (const s of mossStrands(width, height, seed)) {
    const [tx, ty] = [s.x + s.lean, s.base - s.height];
    line(colors.stem, 1.5, s.x, s.base, tx, ty);
    // Needles up the stem.
    for (const along of [0.35, 0.65]) {
      const [x, y] = [s.x + s.lean * along, s.base - s.height * along];
      line(colors.stem, 1, x, y, x - 3.5, y - 3.5);
      line(colors.leaf, 1, x, y, x + 3.5, y - 3.5);
    }
    // The star: seen at a slant, so it is flatter than it is wide.
    const top = s.light > 0.62 ? colors.bright : s.light > 0.25 ? colors.tip : colors.leaf;
    for (let spoke = 0; spoke < s.spokes; spoke++) {
      const angle = s.turn + (spoke * Math.PI * 2) / s.spokes;
      const [dx, dy] = [Math.cos(angle) * s.star, Math.sin(angle) * s.star * 0.65];
      line(colors.leaf, 1.2, tx, ty + 1.5, tx + dx, ty + 1.5 + dy);
      line(top, 0.9, tx, ty, tx + dx * 0.9, ty + dy * 0.9 - 0.5);
    }
  }
}
