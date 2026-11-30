// COI-3495: a Messages row sent by this seat shows this seat's own creature.
// A row's target is a session name and the art is keyed by role slug, so a
// lookup by target found nothing and drew an empty square.
import { expect, SEATS, test, type Bed, openSideTab } from "../harness.ts";

const message = (id: string, from: string, target: string) => ({
  type: "message",
  message: { id, from, target, session: SEATS.imp.id, state: "delivered", text: "Run the gate." },
});

async function openMessages(bed: Bed) {
  await openSideTab(bed.page, "Messages");
}

test("a row sent by this seat shows this seat's creature, not an empty square", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  bed.mock.push(message("peer-1", "eng-platform Beetle-Ox", "frontend-eng"));
  bed.mock.push(message("self-1", "frontend-eng Imp-Dragonfly", "sysadmin-senior-turtle-ox"));
  await openMessages(bed);

  for (const [name, who] of [[/Beetle-Ox/, "a peer's row"], [/^this seat/, "this seat's own row"]] as const) {
    const row = bed.page.getByRole("button", { name });
    await expect(row, who).toHaveCount(1);
    const art = row.locator("img.creature");
    await expect(art, `${who} shows creature art`).toHaveCount(1);
    expect(await art.evaluate((img: HTMLImageElement) => img.complete && img.naturalWidth > 0), `${who} art loaded`).toBe(true);
  }
  // Compared by eye in the report, not against a baseline, until a Linux baseline exists.
  await bed.step("rows", { compare: false });
});
