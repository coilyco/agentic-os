// `/command` completion in the composer: the seat harness's slash commands, then the
// argument a command takes. The names come from the seat's own harness through the
// daemon, so a client that has none offers nothing (COI-3457).

export interface SlashCommand {
  /** Without the slash. */
  name: string;
  /** What the command's argument is. Absent when it takes none worth offering. */
  arg?: "mcp-server";
  summary?: string;
}

export interface SeatHints {
  commands: SlashCommand[];
  /** The seat's MCP server names, as its own harness lists them. */
  servers: string[];
}

export interface SlashToken {
  /** Index of the first character this token replaces. */
  start: number;
  end: number;
  /** What was typed in the token, before the caret. */
  query: string;
  kind: "command" | "argument";
  /** The command an argument belongs to. */
  command?: string;
}

/** The slash token the caret is in, or null. A slash command opens the message, so a
 * slash further in (a path, a fraction) never triggers. */
export function findSlash(text: string, caret: number): SlashToken | null {
  const before = text.slice(0, caret);
  const rest = /^[^\s]*/.exec(text.slice(caret));
  const end = caret + (rest ? rest[0].length : 0);
  const word = /^\/([^\s/]*)$/.exec(before);
  if (word) return { start: 1, end, query: word[1] ?? "", kind: "command" };
  const arg = /^\/([^\s/]+) ([^\s]*)$/.exec(before);
  if (arg) return { start: caret - (arg[2] ?? "").length, end, query: arg[2] ?? "", kind: "argument", command: arg[1] };
  return null;
}

export interface SlashOffer {
  value: string;
  summary: string;
}

/** What the prefix offers, in name order. An argument is offered only for a command
 * that names what it takes. */
export function slashMatches(hints: SeatHints | null | undefined, token: SlashToken): SlashOffer[] {
  if (!hints) return [];
  const prefix = token.query.toLowerCase();
  if (token.kind === "command") {
    return hints.commands
      .filter((command) => command.name.toLowerCase().startsWith(prefix))
      .map((command) => ({ value: command.name, summary: command.summary ?? "" }))
      .sort((a, b) => a.value.localeCompare(b.value));
  }
  const command = hints.commands.find((entry) => entry.name === token.command);
  if (command?.arg !== "mcp-server") return [];
  return hints.servers
    .filter((name) => name.toLowerCase().startsWith(prefix))
    .map((name) => ({ value: name, summary: "" }))
    .sort((a, b) => a.value.localeCompare(b.value));
}

/** Replaces the token with the chosen value and nothing after it, so the next key is
 * the person's. The caret lands after it. */
export function insertSlash(text: string, token: SlashToken, value: string): { text: string; caret: number } {
  const head = text.slice(0, token.start) + value;
  return { text: head + text.slice(token.end), caret: head.length };
}
