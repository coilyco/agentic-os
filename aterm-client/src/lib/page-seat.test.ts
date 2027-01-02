import { expect, it } from "vitest";
import { publisherOf } from "./page-seat";
import type { Host } from "./protocol";

const host = (id: string, extra: Partial<Host> = {}) => ({ id, ...extra }) as Host;

it("names the seat and its machine only when the page has both and the device lists that machine", () => {
  const hosts = [host("a", { daemonId: "dmn_a" }), host("b", { brokered: { daemonId: "dmn_b", substrate: "x" } as Host["brokered"] })];
  expect(publisherOf({ seat: "s1", daemon: "dmn_a" }, hosts)).toEqual({ host: hosts[0], seat: "s1" });
  expect(publisherOf({ seat: "s2", daemon: "dmn_b" }, hosts)?.host).toBe(hosts[1]);
  expect(publisherOf({ seat: "s1" }, hosts), "no machine named").toBeNull();
  expect(publisherOf({ daemon: "dmn_a" }, hosts), "no seat named").toBeNull();
  expect(publisherOf({ seat: "s1", daemon: "dmn_z" }, hosts), "a machine this device does not list").toBeNull();
  expect(publisherOf(undefined, hosts)).toBeNull();
});
