// COI-5147: a stopped bed leaves no app listener behind to write into the next test.
import { expect, it } from "vitest";
import { SEATS, startBed } from "./bed.ts";

it("a popstate that arrives after stop writes nothing, because the app's listener is gone", async () => {
  const bed = await startBed();
  // With a seat open, the app's popstate handler would store the host as last open.
  await bed.openSeat(SEATS.imp);
  await bed.stop();
  localStorage.clear();
  window.dispatchEvent(new PopStateEvent("popstate", { state: null }));
  expect(localStorage.getItem("aterm.last-open.v1")).toBeNull();
});
