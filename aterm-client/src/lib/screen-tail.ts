// The last bytes a seat's terminal drew, kept in memory per seat (COI-3614). Reopening a
// seat writes them back at once and asks the daemon only for what came after, by offset.
// Each chunk keeps the size it was drawn at (COI-3246). Nothing is stored on the device.

export const TAIL_BYTES = 1024 * 1024;
export const MAX_SEATS = 6;
// How far a draw looks past a cut front for a clean place to start.
const CUT_LOOKAHEAD = 64 * 1024;

export interface Size {
  rows: number;
  cols: number;
}

/** Bytes drawn at one size, which is absent when the host never said one. */
export interface Run {
  data: Uint8Array;
  size?: Size;
}

export const sameSize = (a: Size | undefined, b: Size | undefined): boolean => a?.rows === b?.rows && a?.cols === b?.cols;

interface Tail {
  /** Names the run of the seat these bytes belong to, so a restarted seat starts over. */
  tag: string;
  chunks: Run[];
  bytes: number;
  /** The size the host draws at for the bytes still to come. */
  size?: Size;
  /** The front was trimmed, at a byte that may sit inside an escape sequence. */
  cut: boolean;
  /** The stream offset after the last byte held. */
  end: number;
}

export interface Noted {
  /** What the terminal still has to draw, or null when it has all of it already. */
  data: Uint8Array | null;
  /** The held bytes do not join this frame, so the screen is cleared first. */
  reset: boolean;
}

export class ScreenTails {
  private tails = new Map<string, Tail>();

  /** Starts keeping this seat, or starts over when it is a different run of it. */
  keep(name: string, tag: string): void {
    const held = this.tails.get(name);
    this.tails.delete(name);
    this.tails.set(name, held && held.tag === tag ? held : { tag, chunks: [], bytes: 0, end: -1, cut: false });
    for (const old of [...this.tails.keys()].slice(0, Math.max(0, this.tails.size - MAX_SEATS))) this.tails.delete(old);
  }

  /** Forgets what was drawn but keeps the seat, for a screen asked for whole. */
  clear(name: string): void {
    const held = this.tails.get(name);
    if (held) Object.assign(held, { chunks: [], bytes: 0, end: -1, cut: false });
  }

  /** The host's `size`, which holds for every frame after it. */
  sized(name: string, rows: number, cols: number): void {
    const held = this.tails.get(name);
    if (held) held.size = { rows, cols };
  }

  sizeOf(name: string): Size | undefined {
    return this.tails.get(name)?.size;
  }

  /** The held bytes as runs of one size, and the offset after them. Null with none. */
  resume(name: string): { runs: Run[]; end: number } | null {
    const held = this.tails.get(name);
    if (!held || held.bytes === 0 || held.end < 0) return null;
    const groups: { chunks: Uint8Array[]; size?: Size }[] = [];
    for (const chunk of held.chunks) {
      const last = groups.at(-1);
      if (last && sameSize(last.size, chunk.size)) last.chunks.push(chunk.data);
      else groups.push({ chunks: [chunk.data], size: chunk.size });
    }
    const runs = groups.map(({ chunks, size }): Run => ({ data: joined(chunks), ...(size ? { size } : {}) }));
    if (held.cut) runs[0]!.data = cleanStart(runs[0]!.data);
    return { runs, end: held.end };
  }

  /** Takes one output frame. A later frame with no offset ends keeping the seat. */
  note(name: string, data: Uint8Array, offset: number | undefined): Noted {
    const held = this.tails.get(name);
    if (!held) return { data, reset: false };
    // The daemon leaves `offset` out at 0, so a first frame without one starts at 0.
    const at = offset === undefined && held.end < 0 ? 0 : offset;
    if (at === undefined || !Number.isFinite(at)) {
      this.tails.delete(name);
      return { data, reset: false };
    }
    offset = at;
    const end = offset + data.length;
    if (held.end >= 0 && end <= held.end) return { data: null, reset: false };
    if (held.end < 0 || offset > held.end) {
      const reset = held.end >= 0;
      Object.assign(held, { chunks: [], bytes: 0, cut: false });
      this.append(held, data, end);
      return { data, reset };
    }
    const fresh = offset < held.end ? data.subarray(held.end - offset) : data;
    this.append(held, fresh, end);
    return { data: fresh, reset: false };
  }

  private append(held: Tail, data: Uint8Array, end: number): void {
    held.chunks.push({ data, ...(held.size ? { size: held.size } : {}) });
    held.bytes += data.length;
    held.end = end;
    while (held.bytes > TAIL_BYTES) {
      const first = held.chunks[0]!;
      const over = held.bytes - TAIL_BYTES;
      held.cut = true;
      if (first.data.length <= over) {
        held.chunks.shift();
        held.bytes -= first.data.length;
      } else {
        first.data = first.data.subarray(over);
        held.bytes -= over;
      }
    }
  }
}

function joined(chunks: Uint8Array[]): Uint8Array {
  const bytes = new Uint8Array(chunks.reduce((sum, chunk) => sum + chunk.length, 0));
  let at = 0;
  for (const chunk of chunks) (bytes.set(chunk, at), (at += chunk.length));
  return bytes;
}

// The next escape, else the next line, else the next whole character.
function cleanStart(data: Uint8Array): Uint8Array {
  const near = data.subarray(0, CUT_LOOKAHEAD);
  let at = near.indexOf(0x1b);
  if (at < 0) at = near.indexOf(0x0a) + 1;
  if (at === 0) while (at < data.length && (data[at]! & 0xc0) === 0x80) at++;
  return data.subarray(at);
}
