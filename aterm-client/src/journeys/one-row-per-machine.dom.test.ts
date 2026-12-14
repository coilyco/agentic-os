// Two routes to one daemon are one Hosts row, told apart only by its id (COI-4788).
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const tabs = () => screen.queryAllByRole("tab").filter((tab) => tab.id.startsWith("tab-host-") && tab.id !== "tab-host-mock").map((tab) => tab.querySelector(".name")!.textContent);

it("folds a saved route into the daemon it reaches, and keeps a separate daemon apart", async () => {
  bed = await startBed({ daemonId: "daemon-mac" });
  const again = await bed.another({ daemonId: "daemon-mac" });
  const pod = await bed.another({ daemonId: "daemon-pod" });
  localStorage.setItem("aterm.hosts.v1", JSON.stringify([{ label: "alias", address: again.address }, { label: "pod", address: pod.address }]));
  await bed.load();
  await bed.host();
  await until(() => tabs().join() === "this Mac,pod", "one row for each daemon");

  fireEvent.click(screen.getByRole("tab", { name: /^this Mac/ }));
  await until(() => screen.queryByText("Also reached: alias (saved on this device)."), "the folded route on the host page");
});

it("keeps every route when no daemon says who it is", async () => {
  bed = await startBed();
  const other = await bed.another();
  localStorage.setItem("aterm.hosts.v1", JSON.stringify([{ label: "alias", address: other.address }]));
  await bed.load();
  await bed.host();
  await until(() => tabs().join() === "this Mac,alias", "both rows");
});
