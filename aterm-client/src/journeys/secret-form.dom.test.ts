// COI-5710: a seat's secret form. The value goes to the daemon, never to the page.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const card = () => screen.queryByRole("region", { name: /^Secret for eng-platform Beetle-Ox/ });
const save = () => screen.getByRole("button", { name: "Save" }) as HTMLButtonElement;
const typeInto = async (value: string) => {
  fireEvent.input(field(), { target: { value } });
  await until(() => !save().disabled, "Save to enable");
};
const field = () => screen.getByLabelText("Secret for /seats/eco/api-key") as HTMLInputElement;

it("a form shows the path and note, takes the value in a password field, and clears it on Save", async () => {
  bed = await startBed({ secrets: true });
  await bed.openSeat(SEATS.imp);
  bed.mock.askSecret({ path: "/seats/eco/api-key", note: "for the eco mod sync" });
  const shown = await until(card, "the secret form");
  expect(shown.textContent).toContain("/seats/eco/api-key");
  expect(shown.textContent).toContain("for the eco mod sync");
  expect(field().type, "typed characters are hidden").toBe("password");
  expect(field().autocomplete).toBe("off");

  await typeInto("hunter2-value");
  fireEvent.click(save());
  await until(() => !card(), "the form to go");
  expect(bed.mock.secretsStored()).toEqual({ "/seats/eco/api-key": "hunter2-value" });
  expect(document.body.textContent, "the value is on no page text").not.toContain("hunter2");
});

it("a refused write keeps the form with the reason, and Dismiss cancels it", async () => {
  bed = await startBed({ secrets: true });
  await bed.openSeat(SEATS.imp);
  bed.mock.askSecret({ path: "/seats/eco/api-key" });
  await until(card, "the secret form");
  await typeInto("refuse-me");
  fireEvent.click(save());
  await until(() => screen.queryByRole("alert"), "the refusal");
  expect(card(), "the form stays for another try").not.toBeNull();
  expect(field().value, "the field was cleared on send").toBe("");
  fireEvent.click(screen.getByRole("button", { name: /^Dismiss the secret form from/ }));
  await until(() => !card(), "the form to go");
  expect(bed.mock.secretsStored()).toEqual({});
});
