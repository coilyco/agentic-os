// the Linear screen (COI-5984): the records waiting on you, one read whole, a comment
// and a status change from it. The daemon half is references/linear-records.md, and
// the mock speaks it.
import { afterEach, expect, it } from "vitest";
import type { MockLinear } from "../testing/mock-daemon.ts";
import { fireEvent, screen, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const todo = { name: "Todo", type: "unstarted" };
const records = (): MockLinear["records"] => [
  { key: "COI-10", title: "Decide the waiting marker", status: todo, updated: "2026-12-27T15:00:00Z", description: "Which **label** counts as waiting?", comments: [{ id: "c1", author: "Seat", created: "2026-12-27T14:00:00Z", body: "First comment" }, { id: "c2", author: "Seat", created: "2026-12-27T14:30:00Z", body: "Second comment" }], parent: { key: "COI-1", title: "The parent" } },
  { key: "COI-11", title: "Pick a colour", status: { name: "In Progress", type: "started" }, updated: "2026-12-27T13:00:00Z" },
  { key: "COI-12", title: "Already finished", status: { name: "Done", type: "completed" } },
];

async function open(linear: MockLinear | undefined, device: "desktop" | "phone" = "desktop"): Promise<void> {
  bed = await startBed({ device, linear });
  await bed.load();
  fireEvent.click(await bed.host());
}

const entry = () => screen.queryByRole("button", { name: /^Linear$/ });
const rows = () => [...document.querySelectorAll<HTMLElement>(".linear .row")];

async function toList(linear: MockLinear | undefined = { write: true, records: records() }, device: "desktop" | "phone" = "desktop"): Promise<void> {
  await open(linear, device);
  fireEvent.click(await until(entry, "the Linear button"));
  // Loading is a status. A list, an empty list or a failure is what settles it.
  await until(() => rows().length > 0 || document.querySelector(".linear .th-empty:not([role=status])"), "the list");
}

async function toRecord(key = "COI-10"): Promise<void> {
  await toList();
  fireEvent.click(await until(() => rows().find((row) => row.dataset.key === key), `the ${key} row`));
  await until(() => document.querySelector(".record"), "the record");
}

it("offers no Linear screen on a host without a sign-in", async () => {
  await open(undefined);
  await screen.findByRole("region", { name: "Seats" });
  expect(entry()).toBeNull();
});

it("lists the records waiting, newest first as the host sent them, and leaves a finished one out", async () => {
  await toList();
  expect(rows().map((row) => row.dataset.key)).toEqual(["COI-10", "COI-11"]);
  expect(rows()[0]!.textContent).toContain("Decide the waiting marker");
  expect(rows()[0]!.textContent).toContain("Todo");
  expect(bed.mock.linearCalls[0]).toMatchObject({ type: "linear_list", list: "waiting" });
});

it("says plainly that nothing is waiting, and why the list can be empty", async () => {
  await toList({ write: true, records: [] });
  const empty = document.querySelector(".linear .th-empty")!;
  expect(empty.textContent).toContain("Nothing is waiting on you.");
  expect(empty.textContent).toContain("this host's Linear file");
});

it("says the connector is not answering, and offers another try", async () => {
  await toList({ write: true, records: records(), state: "unavailable" });
  const alert = await until(() => document.querySelector(".linear [role=alert]"), "the failure");
  expect(alert.textContent).toContain("Linear is not answering");
  expect(within(alert as HTMLElement).getByRole("button", { name: "Try again" })).toBeTruthy();
});

it("reads a record whole: its description, its comments oldest first, its parent", async () => {
  await toRecord();
  const record = document.querySelector<HTMLElement>(".record")!;
  expect(record.textContent).toContain("Which label counts as waiting?");
  expect([...record.querySelectorAll(".comments li")].map((li) => li.textContent)).toEqual([expect.stringContaining("First comment"), expect.stringContaining("Second comment")]);
  expect(record.textContent).toContain("COI-1 The parent");
  expect(bed.mock.linearCalls.at(-1)).toMatchObject({ type: "linear_record", key: "COI-10" });
});

it("offers the statuses the host named and none of its own", async () => {
  await toRecord();
  const moves = [...document.querySelectorAll(".moves button")].map((button) => button.textContent);
  expect(moves).toEqual(["In Progress", "Done", "Canceled"]);
});

it("posts a comment from a tap, shows it, and clears the box", async () => {
  await toRecord();
  const box = screen.getByLabelText("Comment on COI-10") as HTMLTextAreaElement;
  const post = screen.getByRole("button", { name: "Comment" }) as HTMLButtonElement;
  expect(post.disabled, "nothing to post yet").toBe(true);
  fireEvent.input(box, { target: { value: "Answering from Treehouse" } });
  await until(() => !post.disabled, "the Comment button to wake");
  fireEvent.click(post);
  await until(() => document.querySelectorAll(".comments li").length === 3, "the new comment");
  expect(bed.mock.linearCalls.find((call) => call.type === "linear_comment")).toMatchObject({ key: "COI-10", body: "Answering from Treehouse" });
  expect((screen.getByLabelText("Comment on COI-10") as HTMLTextAreaElement).value).toBe("");
  expect([...document.querySelectorAll("[role=status]")].map((region) => region.textContent)).toContain("Comment posted.");
});

it("moves a record's status, shows it, and drops it from the waiting list", async () => {
  await toRecord();
  fireEvent.click(screen.getByRole("button", { name: "Done" }));
  await until(() => document.querySelector(".record .status")?.textContent === "Done", "the new status");
  expect(bed.mock.linearCalls.find((call) => call.type === "linear_status")).toMatchObject({ key: "COI-10", to: "Done" });
  fireEvent.click(screen.getByRole("button", { name: "Back to the list" }));
  await until(() => rows().length === 1, "the shorter list");
  expect(rows()[0]!.dataset.key).toBe("COI-11");
});

it("keeps what was typed when the host refuses the comment, and says why", async () => {
  const linear: MockLinear = { write: true, records: records() };
  await toList(linear);
  fireEvent.click(await until(() => rows()[0], "a row"));
  await until(() => document.querySelector(".record"), "the record");
  linear.refuse = "session_descendant";
  fireEvent.input(screen.getByLabelText("Comment on COI-10"), { target: { value: "Do not lose this" } });
  fireEvent.click(screen.getByRole("button", { name: "Comment" }));
  const alert = await until(() => document.querySelector(".write [role=alert]"), "the refusal");
  expect(alert.textContent).toContain("Not posted.");
  expect(alert.textContent).toContain("started by an agent session");
  expect((screen.getByLabelText("Comment on COI-10") as HTMLTextAreaElement).value).toBe("Do not lose this");
});

it("keeps a draft when you go back to the list and open the record again", async () => {
  await toRecord();
  fireEvent.input(screen.getByLabelText("Comment on COI-10"), { target: { value: "Half a thought" } });
  fireEvent.click(screen.getByRole("button", { name: "Back to the list" }));
  fireEvent.click(await until(() => rows()[0], "the list again"));
  await until(() => document.querySelector(".record"), "the record again");
  expect((screen.getByLabelText("Comment on COI-10") as HTMLTextAreaElement).value).toBe("Half a thought");
});

it("shows no reply or status control on a host that cannot write, and says so", async () => {
  await toList({ records: records() });
  fireEvent.click(await until(() => rows()[0], "a row"));
  await until(() => document.querySelector(".record"), "the record");
  expect(screen.queryByLabelText("Comment on COI-10")).toBeNull();
  expect(document.querySelector(".moves")).toBeNull();
  expect(document.querySelector(".record")!.textContent).toContain("cannot change it");
});

it("says a record Linear has no copy of is not there, and goes back to the list", async () => {
  const linear: MockLinear = { write: true, records: records() };
  await toList(linear);
  fireEvent.click(await until(() => rows()[0], "a row"));
  await until(() => document.querySelector(".record"), "the record");
  fireEvent.click(screen.getByRole("button", { name: /COI-1 The parent/ }));
  const alert = await until(() => document.querySelector(".linear [role=alert]"), "the missing record");
  expect(alert.textContent).toContain("COI-1 did not load.");
  expect(alert.textContent).toContain("no record by that name");
  fireEvent.click(screen.getByRole("button", { name: "Back to the list" }));
  await until(() => rows().length === 2, "the list");
});

it("lays the same screen out on a phone, with one Back that goes up a level at a time", async () => {
  await toList(undefined, "phone");
  fireEvent.click(await until(() => rows()[0], "a row"));
  await until(() => document.querySelector(".record"), "the record");
  fireEvent.click(screen.getByRole("button", { name: "Back to the list" }));
  await until(() => rows().length === 2, "the list");
  fireEvent.click(screen.getByRole("button", { name: "Back" }));
  await screen.findByRole("region", { name: "Seats" });
});
