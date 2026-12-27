// A sign-in window on another desktop is named in the notice stack (COI-5731).
import { mount, unmount } from "svelte";
import { expect, it, vi } from "vitest";
import NoticeStack from "./NoticeStack.svelte";
import { app } from "../lib/app.svelte";

// Importing the app checks its hosts, which would dial a real daemon.
vi.hoisted(() => {
  window.matchMedia = () => ({ matches: false, addEventListener() {}, removeEventListener() {} }) as never;
  globalThis.WebSocket = class {
    addEventListener() {}
    send() {}
    close() {}
  } as never;
});

it("says where the sign-in opened and offers to switch there, until it is closed", async () => {
  app.accounts.openedIn = { app: "Firefox", at: Date.now() };
  const view = mount(NoticeStack, { target: document.body });
  const card = document.querySelector('section[aria-label="Sign-in opened on another desktop"]')!;
  expect(card.textContent).toContain("Sign-in opened in Firefox on another desktop.");
  expect([...card.querySelectorAll("button")].map((button) => button.textContent?.trim() || button.getAttribute("aria-label"))).toEqual(["Switch to Firefox", "Close"]);
  (card.querySelector('button[aria-label="Close"]') as HTMLButtonElement).click();
  await Promise.resolve();
  expect(app.accounts.openedIn).toBeNull();
  void unmount(view);
  document.body.innerHTML = "";
});
