// COI-3898 phone sample, for Kai to judge. Not a gate: it only takes pictures.
import { kindOf, SEATS, test } from "../harness.ts";

test("phone sample: a vine along the seat header's rule", async ({ bed }, info) => {
  test.skip(kindOf(info) !== "phone", "the phone sample");
  await bed.openSeat(SEATS.imp);
  await bed.step("dark", { compare: false });
  await bed.page.emulateMedia({ colorScheme: "light" });
  await bed.page.evaluate(() => document.documentElement.setAttribute("data-theme", "light"));
  await bed.step("light", { compare: false });
});
