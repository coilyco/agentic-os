// COI-3619: the WebView commits local storage late, so a force-stop soon after typing can
// lose words. A second copy in IndexedDB brings them back. These tests lose the first.
import { afterEach, expect, it } from "vitest";
import { composer, pause, SEATS, startBed, typeInto, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const STORED = "aterm.drafts.v1";
const key = `local/${SEATS.imp.id}`;
// A read waits behind the put, so a copy it finds is one that has committed.
const mirrored = (id: string) =>
  new Promise<string | undefined>((done) => {
    const open = indexedDB.open("aterm.draft-words.v1", 1);
    open.onsuccess = () => {
      const get = open.result.transaction("words").objectStore("words").get(id);
      get.onsuccess = () => done(get.result?.text);
      get.onerror = () => done(undefined);
    };
    open.onerror = () => done(undefined);
  });
const mirror = async (words: string | undefined) => expect.poll(() => mirrored(key)).toBe(words);

async function typed(words: string): Promise<void> {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  typeInto(composer(), words);
  await mirror(words);
}

it("brings words back from the mirror when local storage never committed them", async () => {
  await typed("Ask Beetle-Ox whether the gate is green");
  // What a force-stop leaves behind when the WebView had not yet written local storage.
  localStorage.removeItem(STORED);
  await bed.reopenSeat(SEATS.imp);
  await until(() => composer().value === "Ask Beetle-Ox whether the gate is green", "the words back from the mirror");
});

it("never lets an older mirror replace newer words in local storage", async () => {
  await typed("first words");
  // Local storage moves on while the mirror stays behind, as if its put never landed.
  localStorage.setItem(STORED, JSON.stringify({ [key]: { text: "newer words", at: Date.now() + 60_000 } }));
  await bed.reopenSeat(SEATS.imp);
  await until(() => composer().value === "newer words", "the newer words");
});

it("keeps an emptied box empty, so the mirror does not bring old words back", async () => {
  await typed("to be cleared");
  typeInto(composer(), "");
  await mirror(undefined);
  await bed.reopenSeat(SEATS.imp);
  await pause(300);
  expect(composer().value).toBe("");
});

it("keeps an emptied box empty when a mirror delete was cut short by a reload", async () => {
  await typed("to be cleared");
  typeInto(composer(), "");
  await mirror(undefined);
  // Put the old copy back, as if the reload had ended the delete before it committed.
  await new Promise<void>((done) => {
    const open = indexedDB.open("aterm.draft-words.v1", 1);
    open.onsuccess = () => {
      const tx = open.result.transaction("words", "readwrite");
      tx.objectStore("words").put({ key, text: "to be cleared", at: Date.now() - 1000 });
      tx.oncomplete = () => done();
    };
  });
  await bed.reopenSeat(SEATS.imp);
  await pause(300);
  expect(composer().value, "stale words do not come back over an emptied box").toBe("");
});
