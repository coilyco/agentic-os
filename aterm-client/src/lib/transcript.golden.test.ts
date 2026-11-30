// The replies the daemon returns for its own fixtures, run through the client's decoder.
// The files belong to the daemon's tests. This skips where they are not checked out.
import { existsSync, readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { decodeReply, rowsFor } from "./transcript";

const dir = process.env.ATERM_TRANSCRIPT_GOLDEN ?? new URL("../../../aterm/testdata/transcript/", import.meta.url).pathname;

const present = existsSync(`${dir}claude.golden.json`);

describe.skipIf(!present)("the daemon's golden replies", () => {
  // The suite body runs even when skipped, so nothing is read unless the files are there.
  for (const reader of present ? ["claude", "codex", "opencode"] : []) {
    const raw = JSON.parse(readFileSync(`${dir}${reader}.golden.json`, "utf8")) as { items: Record<string, unknown>[] };
    const reply = decodeReply("s", raw as unknown as Record<string, unknown>);

    it(`${reader}: every item decodes, in the order sent`, () => {
      expect(reply.reader).toBe(reader);
      expect(reply.items.map((item) => item.id)).toEqual(raw.items.map((item) => item.id));
    });

    it(`${reader}: a tool step has its class and summary, and an edit its counts`, () => {
      const tools = reply.items.filter((item) => item.kind === "tool");
      expect(tools.length).toBeGreaterThan(1);
      for (const tool of tools) expect(tool.tool?.summary, tool.id).toBeTruthy();
      expect(tools.some((tool) => tool.tool?.ok === false), "a failed call").toBe(true);
      expect(tools.some((tool) => tool.tool?.class === "edit" && tool.tool.diff), "an edit with a diffstat").toBe(true);
    });

    it(`${reader}: every level shows another seat's message with its sender, and Kai's prompts stay (COI-4091)`, () => {
      const peers = reply.items.filter((item) => item.kind === "peer");
      expect(peers.length, "a peer in the fixture").toBeGreaterThan(0);
      for (const peer of peers) expect(peer.from?.identity, peer.id).toBeTruthy();
      const prompts = reply.items.filter((item) => item.kind === "prompt" && item.text).map((item) => item.id);
      for (const level of ["focus", "default", "verbose"] as const) {
        const rows = rowsFor(reply.items, level);
        expect(rows.filter((row) => row.kind === "prompt").map((row) => row.key), level).toEqual(prompts);
        for (const peer of peers) {
          const row = rows.find((each) => each.key === peer.id);
          if (row?.kind === "peer") expect(row.from?.identity, `${level} names the sender`).toBe(peer.from?.identity);
        }
        expect(rows.some((row) => row.kind === "peer"), `${level} shows a peer`).toBe(true);
      }
    });
  }
});
