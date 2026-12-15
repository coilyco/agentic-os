// COI-5009: a seat on screen always has a plain control back to the overview.
import { flushSync, mount, unmount } from "svelte";
import { screen } from "@testing-library/dom";
import { afterEach, expect, it, vi } from "vitest";
import Sidebar from "./Sidebar.svelte";
import { app, overviewShown } from "../lib/app.svelte";

// Importing the app checks its hosts, which would dial a real daemon.
vi.hoisted(() => {
  window.matchMedia = () => ({ matches: false, addEventListener() {}, removeEventListener() {} }) as never;
  globalThis.WebSocket = class {
    addEventListener() {}
    send() {}
    close() {}
  } as never;
});

let view: ReturnType<typeof mount> | undefined;
afterEach(() => {
  if (view) void unmount(view);
  app.hosts = [];
  app.selectedHostId = app.attachedHostId = app.selectedSession = null;
  document.body.innerHTML = "";
});

it("leaves a seat for the overview in one press", () => {
  app.hosts = [{ id: "h", label: "box", address: "box", kind: "mock", status: { kind: "online" } } as never];
  app.selectedHostId = app.attachedHostId = "h";
  app.selectedSession = "s";
  view = mount(Sidebar, { target: document.body });
  flushSync();
  expect(overviewShown()).toBe(false);
  screen.getByRole("button", { name: "Home" }).click();
  flushSync();
  expect(overviewShown()).toBe(true);
  expect(screen.getByRole("button", { name: "Home" }).getAttribute("aria-current")).toBe("page");
});
