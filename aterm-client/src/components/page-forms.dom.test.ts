import { mount, tick, unmount } from "svelte";
import { describe, expect, it, vi } from "vitest";
import { pageDocument, PAGE_SANDBOX } from "../lib/artifact-pages";
import { FORM_SCRIPT } from "../lib/page-forms";
import { PAGE_SANDBOX as PUBLISHED_SANDBOX } from "../lib/treehouse-pages";
import PageFormNotice from "./PageFormNotice.svelte";

const post = async (source: Window | null, data: unknown): Promise<void> => {
  window.dispatchEvent(new MessageEvent("message", { data, source }));
  await tick();
};

describe("a sandboxed page's form (COI-5573)", () => {
  it("can fire submit in both frames, and can never navigate", () => {
    for (const sandbox of [PAGE_SANDBOX, PUBLISHED_SANDBOX]) expect(sandbox.split(" ")).toContain("allow-forms");
    const doc = pageDocument("<form></form>");
    expect(doc).toContain("form-action 'none'");
    expect(doc).toContain(FORM_SCRIPT);
  });

  it("reports a submission no handler takes, and not one a handler or a dialog takes", () => {
    const posted = vi.spyOn(window.parent, "postMessage").mockImplementation(() => {});
    new Function(FORM_SCRIPT)();
    const press = (html: string, taken = false): number => {
      posted.mockClear();
      document.body.innerHTML = html;
      const form = document.querySelector("form")!;
      if (taken) form.addEventListener("submit", (event) => event.preventDefault());
      const event = new SubmitEvent("submit", { bubbles: true, cancelable: true });
      form.dispatchEvent(event);
      return posted.mock.calls.length + (event.defaultPrevented && !taken ? 10 : 0);
    };
    // 1 is the report, 10 that the browser was left no submission to reload the frame on.
    expect(press("<form></form>")).toBe(11);
    expect(press("<form></form>", true)).toBe(0);
    expect(press('<form method="dialog"></form>')).toBe(0);
    posted.mockRestore();
    document.body.innerHTML = "";
  });

  it("says nothing was sent when its own frame reports a blocked form, and only then", async () => {
    const frame = document.body.appendChild(document.createElement("iframe"));
    const view = mount(PageFormNotice, { target: document.body, props: { frame, replyBelow: true } });
    const alert = () => document.querySelector('[role="alert"]')?.textContent;
    await post(window, { treehouse: "form-blocked" });
    await post(frame.contentWindow, { treehouse: "open-link" });
    expect(alert()).toBeUndefined();
    await post(frame.contentWindow, { treehouse: "form-blocked" });
    expect(alert()).toBe("This page's form cannot send, so nothing was sent. Reply below.");
    void unmount(view);
    frame.remove();
  });
});
