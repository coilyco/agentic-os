// COI-3324, COI-4088, COI-4144: no tab row in a phone's sidebar. One switch picks what it
// shows, and it opens on a tab with content. The switch's 44px size and the missing strip
// under the composer are layout, which jsdom does not draw.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

it("no tab row in the sidebar, and one switch that lists four views", async () => {
  bed = await startBed({ device: "phone" });
  await bed.openSeat(SEATS.imp);
  const panel = await bed.sidebar();
  expect(within(panel).queryAllByRole("tab"), "no row of tabs").toHaveLength(0);
  fireEvent.click(panel.querySelector("#side-switch")!);
  const menu = await until(() => screen.queryByRole("menu", { name: "Side panel views" }), "the views menu");
  expect(within(menu).getAllByRole("menuitemradio")).toHaveLength(4);
});

it("a frontend seat with no browser page opens on Messages, not the empty Browser", async () => {
  bed = await startBed({ device: "phone" });
  await bed.openSeat(SEATS.imp);
  await bed.sidebar();
  expect(document.querySelector("#side-panel")?.getAttribute("data-tab")).toBe("messages");
  expect(screen.queryByText(/doesn't stream a browser yet/), "the empty Browser text is not what it opens on").toBeNull();
});
