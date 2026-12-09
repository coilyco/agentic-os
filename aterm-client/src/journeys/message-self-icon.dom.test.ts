// COI-3495: a Messages row sent by this seat shows this seat's own creature.
// A row's target is a session name and the art is keyed by role slug, so a
// lookup by target found nothing and drew an empty square. Art loading is the engine's.
import { afterEach, expect, it } from "vitest";
import { openSideTab, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const message = (id: string, from: string, target: string) => ({
  type: "message",
  message: { id, from, target, session: SEATS.imp.id, state: "delivered", text: "Run the gate." },
});

it("shows this seat's creature on a row it sent, not an empty square", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  bed.mock.push(message("peer-1", "eng-platform Beetle-Ox", "frontend-eng"));
  bed.mock.push(message("self-1", "frontend-eng Imp-Dragonfly", "sysadmin-senior-turtle-ox"));
  await openSideTab(bed, "Messages");

  for (const [name, who] of [[/Beetle-Ox/, "a peer's row"], [/^this seat/, "this seat's own row"]] as const) {
    const row = await until(() => screen.queryAllByRole("button", { name }).filter((button) => button.querySelector("img.creature"))[0], `${who} with art`);
    expect(row.querySelectorAll("img.creature"), `${who} shows creature art`).toHaveLength(1);
    expect(row.querySelector("img.creature")?.getAttribute("src"), `${who} art has a source`).toBeTruthy();
  }
});
