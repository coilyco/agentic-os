// `/` offers the seat's commands, a command that names an argument then offers the seat's
// MCP servers, and picking inserts without sending (COI-3457).
import { afterEach, expect, it } from "vitest";
import { composer, fireEvent, screen, startBed, typeInto, until, within, SEATS, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const HINTS = {
  commands: [{ name: "clear" }, { name: "mcp", arg: "mcp-server" as const, summary: "Manage MCP servers" }, { name: "model" }],
  servers: ["tailnet_coilyco_jev", "tailnet_coilyco_jev_chat", "tailnet_coilyco_linear", "tailnet_coilyco_web"],
};
const offered = (name: string) => within(screen.getByRole("listbox", { name })).getAllByRole("option").map((row) => row.textContent!.replace(/\s+/g, " ").trim());

it("offers /mcp for /m, then the seat's servers after a space, and narrows as the name is typed", async () => {
  bed = await startBed({ hints: HINTS });
  await bed.openSeat(SEATS.imp);

  typeInto(composer(), "/m");
  await until(() => screen.queryByRole("listbox", { name: "Slash commands" }), "the command list");
  expect(offered("Slash commands")).toEqual(["/mcp Manage MCP servers", "/model"]);

  fireEvent.keyDown(composer(), { key: "Enter" });
  await until(() => composer().value === "/mcp", "the picked command, with nothing sent after it");

  typeInto(composer(), "/mcp ");
  await until(() => screen.queryByRole("listbox", { name: "MCP servers" }), "the server list");
  expect(offered("MCP servers")).toEqual(HINTS.servers);

  typeInto(composer(), "/mcp tailnet_coilyco_j");
  await until(() => offered("MCP servers").length === 2, "only the two jev servers");
  typeInto(composer(), "/mcp tailnet_coilyco_jev_c");
  await until(() => offered("MCP servers").length === 1, "one server");

  fireEvent.keyDown(composer(), { key: "Enter" });
  await until(() => composer().value === "/mcp tailnet_coilyco_jev_chat", "the server name");
  expect(bed.mock.typed(SEATS.imp.id)).toEqual([]);
});

it("offers no arguments for a command that names none, and nothing for a slash mid-message", async () => {
  bed = await startBed({ hints: HINTS });
  await bed.openSeat(SEATS.imp);

  typeInto(composer(), "/clear ");
  await new Promise((resolve) => setTimeout(resolve, 50));
  expect(screen.queryByRole("listbox")).toBeNull();

  typeInto(composer(), "see src/lib");
  await new Promise((resolve) => setTimeout(resolve, 50));
  expect(screen.queryByRole("listbox")).toBeNull();
});

it("offers nothing from a daemon that serves no hints", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  typeInto(composer(), "/m");
  await new Promise((resolve) => setTimeout(resolve, 50));
  expect(screen.queryByRole("listbox")).toBeNull();
});
