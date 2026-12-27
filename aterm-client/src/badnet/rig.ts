// The throwaway daemon and the fixture seats the bad-network lane runs against.
// Never the default socket, never the tailnet, and it ends every session when it stops.
import { type ChildProcess, spawn } from "node:child_process";
import { randomUUID } from "node:crypto";
import fs from "node:fs";
import net from "node:net";
import os from "node:os";
import path from "node:path";
import { setTimeout as sleep } from "node:timers/promises";

const HERE = import.meta.dirname;

export interface SeatSpec {
  session: string;
  identity: string;
  conversation: string;
}
const seat = (session: string, identity: string): SeatSpec => ({ session, identity, conversation: randomUUID() });
/** Alpha and Beta stand in for claude. Cards asks a question in a loop. */
export const alpha = seat("badnet-alpha", "Alpha");
export const beta = seat("badnet-beta", "Beta");
export const cards = seat("badnet-cards", "Cards");
export const SEATS = [alpha, beta, cards];

/** One reply frame from the daemon, as the daemon's socket speaks it. */
type Frame = Record<string, unknown>;

export class Rig {
  readonly dir: string;
  readonly sock: string;
  readonly port: number;
  private proc!: ChildProcess;
  private readonly env: NodeJS.ProcessEnv;
  private readonly bin: string;

  private constructor(private readonly aterm: string, port: number) {
    // A unix socket path is capped near 104 bytes, so this lives under /tmp.
    this.dir = fs.mkdtempSync(path.join("/tmp", "badnet-"));
    this.sock = path.join(this.dir, "d.sock");
    this.port = port;
    // The Cards seat's `treehouse ask` needs `treehouse` on the seats' PATH.
    this.bin = path.join(this.dir, "bin");
    fs.mkdirSync(this.bin);
    fs.symlinkSync(path.resolve(aterm), path.join(this.bin, "treehouse"));
    fs.mkdirSync(path.join(this.dir, "home"));
    const keep = ["PATH", "TERM", "LANG", "TMPDIR", "USER", "LOGNAME", "SHELL"];
    this.env = Object.fromEntries(Object.entries(process.env).filter(([key]) => keep.includes(key)));
    Object.assign(this.env, { HOME: path.join(this.dir, "home"), ATERM_STATE_DIR: path.join(this.dir, "state"), TERM: "xterm-256color" });
  }

  /** Starts the daemon and waits for its socket. `aterm` is the built binary. */
  static async start(aterm: string): Promise<Rig> {
    const rig = new Rig(aterm, await freePort());
    const log = fs.openSync(path.join(rig.dir, "daemon.log"), "w");
    rig.proc = spawn(
      aterm,
      ["daemon", "--socket", rig.sock, "--websocket", `127.0.0.1:${rig.port}`, "--tailnet-port", "", "--idle", "0", "--client-dir", rig.dir, "--treehouse-config-dir", "off", "--end-sessions"],
      { env: rig.env, stdio: ["ignore", log, log], detached: true },
    );
    for (let tries = 0; !fs.existsSync(rig.sock); tries++) {
      if (tries >= 100) throw new Error(`the test daemon never opened its socket, see ${rig.dir}/daemon.log`);
      await sleep(100);
    }
    return rig;
  }

  /** Sends frames on the daemon's unix socket and returns one reply each. */
  frames(...frames: Frame[]): Promise<Frame[]> {
    return new Promise((resolve, reject) => {
      const replies: Frame[] = [];
      const conn = net.connect(this.sock);
      let buffer = "";
      let sent = -1;
      const timer = setTimeout(() => (conn.destroy(), reject(new Error("the daemon did not answer in 15s"))), 15_000);
      const send = (frame: Frame) => conn.write(`${JSON.stringify(frame)}\n`);
      const all: Frame[] = [{ type: "hello", format: "aterm.daemon.v1", version: "badnet" }, ...frames];
      conn.on("error", reject);
      conn.on("data", (chunk) => {
        buffer += chunk;
        for (let end = buffer.indexOf("\n"); end >= 0; end = buffer.indexOf("\n")) {
          const reply = JSON.parse(buffer.slice(0, end)) as Frame;
          buffer = buffer.slice(end + 1);
          const frame = all[sent];
          if (!frame) continue;
          if (frame.type !== "hello" && reply.id !== frame.id && reply.type !== "error") continue;
          if (frame.type !== "hello") replies.push(reply);
          sent++;
          if (sent < all.length) send(all[sent]!);
          else {
            clearTimeout(timer);
            conn.end();
            resolve(replies);
          }
        }
      });
      conn.on("connect", () => {
        sent = 0;
        send(all[0]!);
      });
    });
  }

  /** What a seat took, one line per message it submitted. */
  received(spec: SeatSpec): { at: number; text: string }[] {
    const file = path.join(this.dir, `${spec.session}.received`);
    return fs.existsSync(file) ? fs.readFileSync(file, "utf8").split("\n").filter(Boolean).map((line) => JSON.parse(line)) : [];
  }

  /** Every pick the Cards seat took, in order. */
  picks(): string[] {
    const file = path.join(this.dir, "picks.log");
    return fs.existsSync(file) ? fs.readFileSync(file, "utf8").split(/\s+/).filter(Boolean) : [];
  }

  async spawnSeats(): Promise<void> {
    const seatEnv = Object.entries({
      ...this.env,
      ATERM_DAEMON_SOCKET: this.sock,
      CLAUDE_CONFIG_DIR: path.join(this.dir, "claude"),
      PATH: `${this.bin}:${this.env.PATH ?? ""}`,
    }).map(([key, value]) => `${key}=${value}`);
    for (const spec of SEATS) {
      let argv: string[];
      if (spec === cards) {
        const loop = `printf 'Try "\\r\\n'; while :; do p=$(treehouse ask --header Badnet "Pick one" red green blue) && echo "$p" >> ${this.dir}/picks.log && echo "picked $p"; sleep 1; done`;
        argv = ["/bin/sh", "-c", loop];
      } else {
        const transcript = path.join(this.dir, "claude", "projects", "badnet", `${spec.conversation}.jsonl`);
        this.seed(transcript, spec);
        argv = ["python3", path.join(HERE, "seat.py"), transcript, path.join(this.dir, `${spec.session}.received`), spec.identity, "--session-id", spec.conversation];
      }
      const [reply] = await this.frames({ type: "spawn", id: spec.session, session: spec.session, role: "badnet", identity: spec.identity, seat: "claude", argv, cwd: this.dir, rows: 30, cols: 100, env: seatEnv });
      if (reply?.type !== "spawned") throw new Error(`spawning ${spec.session} failed: ${JSON.stringify(reply)}`);
    }
  }

  /** A prompt and a reply already in the transcript, so reading one needs no message. */
  private seed(file: string, spec: SeatSpec): void {
    fs.mkdirSync(path.dirname(file), { recursive: true });
    const stamp = new Date(Date.now() - 600_000).toISOString();
    const first = randomUUID();
    const lines = [
      { type: "user", uuid: first, parentUuid: "", timestamp: stamp, message: { role: "user", content: "Where were we?" } },
      { type: "assistant", uuid: randomUUID(), parentUuid: first, timestamp: stamp, message: { id: "msg_seed", role: "assistant", model: "claude-fixture", stop_reason: "end_turn", content: [{ type: "text", text: `Seeded reply from ${spec.identity}.` }] } },
    ];
    fs.writeFileSync(file, lines.map((line) => `${JSON.stringify(line)}\n`).join(""));
  }

  daemonLog(): string {
    return fs.readFileSync(path.join(this.dir, "daemon.log"), "utf8");
  }

  async stop(): Promise<void> {
    try {
      await this.frames(...SEATS.map((spec) => ({ type: "close", id: spec.session, target: spec.session, force: true })));
    } catch {
      // The daemon may already be gone.
    }
    this.proc.kill("SIGTERM");
    await Promise.race([new Promise((resolve) => this.proc.once("exit", resolve)), sleep(10_000).then(() => this.proc.kill("SIGKILL"))]);
    fs.rmSync(this.dir, { recursive: true, force: true });
  }
}

async function freePort(): Promise<number> {
  return new Promise((resolve) => {
    const probe = net.createServer();
    probe.listen(0, "127.0.0.1", () => {
      const { port } = probe.address() as net.AddressInfo;
      probe.close(() => resolve(port));
    });
  });
}

/** The 1-minute load, which swells a slow journey on a shared host. */
export const load1m = (): number => Math.round(os.loadavg()[0]! * 10) / 10;
