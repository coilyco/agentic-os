// The daemon's rendered typed pages, run with the page's own script over a fake store.
// The fixtures belong to aterm/typed_page_test.go, which fails when they go stale.
import { describe, expect, it, vi } from "vitest";
import checklist from "../testing/fixtures/typed-checklist.html?raw";
import decisions from "../testing/fixtures/typed-decisions.html?raw";
import form from "../testing/fixtures/typed-form.html?raw";

const FIXTURES: Record<string, string> = { "typed-checklist.html": checklist, "typed-decisions.html": decisions, "typed-form.html": form };

interface Store {
  held: Record<string, unknown>;
  writes: [string, unknown][];
  refuse?: string;
  refuseKey?: string;
  /** Reads fail this many times, then the host answers. */
  listFails?: number;
  /** Called by each read, so a test can hold the answer back. */
  listGate?: Promise<void>;
}

function open(name: string, held: Record<string, unknown> = {}, slow: Partial<Store> = {}) {
  const store: Store = { held: { ...held }, writes: [], ...slow };
  const treehouse = {
    store: {
      list: async () => {
        if (store.listFails) {
          store.listFails--;
          throw Object.assign(new Error("offline"), { code: "offline" });
        }
        await store.listGate;
        return { ...store.held };
      },
      get: async (key: string) => store.held[key] ?? null,
      set: async (key: string, value: unknown) => {
        if (store.refuse) throw Object.assign(new Error("refused"), { code: store.refuse });
        if (key === store.refuseKey) throw Object.assign(new Error(`${key} is off its field`), { code: "bad_value" });
        const plain = JSON.parse(JSON.stringify(value));
        store.writes.push([key, plain]);
        store.held[key] = plain;
        if (key === "submitted") store.held.receipt = { delivered: true, to: "scientist-evie" };
      },
      onChange: () => () => {},
    },
  };
  const parsed = new DOMParser().parseFromString(FIXTURES[name]!, "text/html");
  const script = parsed.querySelector("script")!;
  script.remove();
  document.body.innerHTML = parsed.body.innerHTML;
  new Function("treehouse", script.textContent!)(treehouse);

  const fire = (element: Element, type: string) => element.dispatchEvent(new Event(type, { bubbles: true }));
  const unit = (key: string) => document.querySelector(`[data-key="${key}"]`)!;
  const submit = document.getElementById("th-submit") as HTMLButtonElement;
  const status = () => document.getElementById("th-status")!.textContent;
  const fill = (key: string, value: string) => {
    const input = unit(key).querySelector<HTMLInputElement>("[data-value]")!;
    input.value = value;
    fire(input, "change");
  };
  const tick = (key: string) => unit(key).querySelector<HTMLInputElement>(".th-check")!.click();
  const send = () => submit.click();
  const loading = () => !document.getElementById("th-loading")!.hidden;
  const frozen = () => [...document.querySelectorAll<HTMLInputElement>("#th-typed input")].every((each) => each.disabled);
  return { store, unit, submit, status, fill, tick, send, fire, loading, frozen };
}

const settled = (check: () => void) => vi.waitFor(check, { timeout: 4000 });

let page: ReturnType<typeof open> | undefined;
// The page holds still until its saved answers are read.
const ready = () => settled(() => expect(page!.loading()).toBe(false));

describe("a checklist page", () => {
  it("stores each tick and note as it is given, then submits and says where it went", async () => {
    page = open("typed-checklist.html");
    await ready();
    expect(page.submit.type).toBe("button"); // a sandboxed frame never submits a form
    page.tick("c.ser8");
    await settled(() => expect(page!.store.writes).toEqual([["c.ser8", { checked: true, note: "" }]]));
    const item = page.unit("c.kserv");
    const add = item.querySelector<HTMLElement>("[data-add-note]")!;
    add.querySelector("button")!.click();
    const note = item.querySelector<HTMLElement>("[data-note-wrap]")!;
    expect([add.hidden, note.hidden]).toEqual([true, false]);
    // A kit class sets `display`, which would leave a hidden element on screen.
    expect([add.className, note.className]).toEqual(["", ""]);
    page.fill("c.kserv", "no route");
    await settled(() => expect(page!.store.held["c.kserv"]).toEqual({ checked: false, note: "no route" }));
    page.send();
    await settled(() => expect(page!.status()).toContain("Sent, seat told."));
    expect(page.store.writes.at(-1)![0]).toBe("submitted");
  });

  it("sends a note still being typed before the submit", async () => {
    page = open("typed-checklist.html");
    await ready();
    expect(page.submit.type).toBe("button"); // a sandboxed frame never submits a form
    const input = page.unit("c.notes").querySelector<HTMLInputElement>("[data-value]")!;
    input.value = "half typed";
    page.fire(input, "input");
    page.send();
    await settled(() => expect(page!.store.writes.map(([key]) => key)).toEqual(["c.notes", "submitted"]));
  });

  it("shows what is stored, and how the last submit went", async () => {
    page = open("typed-checklist.html", {
      "c.ser8": { checked: true, note: "seen" },
      submitted: {},
      receipt: { delivered: false },
    });
    await ready();
    await settled(() => expect(page!.status()).toContain("Saved, seat not running"));
    expect(page.unit("c.ser8").querySelector<HTMLInputElement>(".th-check")!.checked).toBe(true);
    expect(page.unit("c.ser8").querySelector<HTMLInputElement>("[data-value]")!.value).toBe("seen");
    expect(page.unit("c.ser8").querySelector<HTMLElement>("[data-note-wrap]")!.hidden).toBe(false);
  });

  it("keeps an answer a locked device could not save, and sends it on Submit", async () => {
    page = open("typed-checklist.html");
    await ready();
    expect(page.submit.type).toBe("button"); // a sandboxed frame never submits a form
    page.store.refuse = "locked";
    page.tick("c.ser8");
    await settled(() => expect(page!.status()).toContain("Unlock this device"));
    page.store.refuse = undefined;
    page.send();
    await settled(() => expect(page!.store.writes.map(([key]) => key)).toEqual(["c.ser8", "submitted"]));
  });
});

describe("a page opened before its saved answers arrive", () => {
  const saved = { "c.ser8": { checked: true, note: "no route" }, "c.notes": { checked: true, note: "" } };

  it("says it is loading, holds every control and Submit, then shows the answers", async () => {
    let arrive!: () => void;
    page = open("typed-checklist.html", saved, { listGate: new Promise((done) => (arrive = done)) });
    expect(page.loading()).toBe(true);
    expect(page.frozen()).toBe(true);
    expect(page.submit.disabled).toBe(true);
    expect(document.getElementById("th-typed")!.getAttribute("aria-busy")).toBe("true");
    arrive();
    await settled(() => expect(page!.loading()).toBe(false));
    expect(page.frozen()).toBe(false);
    expect(page.unit("c.ser8").querySelector<HTMLInputElement>(".th-check")!.checked).toBe(true);
    expect(page.unit("c.ser8").querySelector<HTMLInputElement>("[data-value]")!.value).toBe("no route");
    expect(page.submit.disabled).toBe(false);
  });

  it("asks again when the host will not answer yet, and says so", async () => {
    page = open("typed-checklist.html", saved, { listFails: 2 });
    await settled(() => expect(document.querySelector("#th-loading p")!.textContent).toContain("Still loading"));
    expect(page.unit("c.ser8").querySelector<HTMLInputElement>(".th-check")!.checked).toBe(false);
    await vi.waitFor(() => expect(page!.loading()).toBe(false), { timeout: 6000 });
    expect(page.unit("c.ser8").querySelector<HTMLInputElement>(".th-check")!.checked).toBe(true);
  }, 10_000);

  it("never saves over what it was not shown: a submit after the reload keeps every earlier answer", async () => {
    page = open("typed-checklist.html", saved);
    await settled(() => expect(page!.loading()).toBe(false));
    page.tick("c.kserv");
    await settled(() => expect(page!.store.held["c.kserv"]).toEqual({ checked: true, note: "" }));
    page.send();
    await settled(() => expect(page!.status()).toContain("Sent, seat told."));
    expect(page.store.held).toMatchObject(saved);
    expect(page.store.writes.map(([key]) => key)).toEqual(["c.kserv", "submitted"]);
  });
});

describe("a form page", () => {
  it("saves the other answers past one the daemon refuses, and holds the submit", async () => {
    page = open("typed-form.html");
    await ready();
    page.store.refuseKey = "f.name";
    page.fill("f.name", "v2");
    page.fill("f.hosts", "3");
    page.tick("f.ok");
    await settled(() => expect(page!.store.held).toMatchObject({ "f.hosts": 3, "f.ok": true }));
    page.send();
    await settled(() => expect(page!.status()).toContain("Not saved: f.name is off its field"));
    expect(page.store.held).not.toHaveProperty("submitted");
    page.store.refuseKey = undefined;
    page.send();
    await settled(() => expect(page!.store.writes.map(([key]) => key).slice(-2)).toEqual(["f.name", "submitted"]));
  });

  it("holds Submit until the required fields are filled, and stores typed values", async () => {
    page = open("typed-form.html");
    await ready();
    expect(page.submit.disabled).toBe(true);
    page.fill("f.name", "v2");
    page.fill("f.hosts", "3");
    page.fill("f.lane", "safe");
    expect(page.submit.disabled).toBe(true);
    page.tick("f.ok");
    expect(page.submit.disabled).toBe(false);
    await settled(() =>
      expect(page!.store.held).toMatchObject({ "f.name": "v2", "f.hosts": 3, "f.lane": "safe", "f.ok": true }),
    );
    page.fill("f.name", "  ");
    expect(page.submit.disabled).toBe(true);
    expect(page.status()).toContain("1 required field");
    await settled(() => expect(page!.store.held["f.name"]).toBeNull());
  });
});

describe("a decision list", () => {
  it("stores a choice, lets custom words replace it, and submits", async () => {
    page = open("typed-decisions.html");
    await ready();
    page.unit("d.ship").querySelector<HTMLInputElement>('input[value="approve"]')!.click();
    await settled(() => expect(page!.store.held["d.ship"]).toEqual({ by: "person", option: "approve" }));
    page.unit("d.lane").querySelector<HTMLInputElement>('input[value="fast"]')!.click();
    const custom = page.unit("d.lane").querySelector<HTMLInputElement>("[data-custom]")!;
    custom.value = "later";
    page.fire(custom, "input");
    page.fire(custom, "change");
    expect(page.unit("d.lane").querySelector("input:checked")).toBeNull();
    await settled(() => expect(page!.store.held["d.lane"]).toEqual({ by: "person", custom: "later" }));
    page.send();
    await settled(() => expect(page!.status()).toContain("Sent, seat told."));
  });

  it("shows a default as one, and keeps it one through a note", async () => {
    page = open("typed-decisions.html", { "d.ship": { option: "defer", by: "default" } });
    await ready();
    const defaulted = () => page!.unit("d.ship").querySelector<HTMLElement>("[data-defaulted]")!;
    await settled(() => expect(defaulted().hidden).toBe(false));
    page.fill("d.ship", "fine by me");
    await settled(() => expect(page!.store.held["d.ship"]).toEqual({ by: "default", option: "defer", note: "fine by me" }));
    page.unit("d.ship").querySelector<HTMLInputElement>('input[value="approve"]')!.click();
    expect(defaulted().hidden).toBe(true);
    await settled(() => expect(page!.store.held["d.ship"]).toMatchObject({ by: "person", option: "approve" }));
  });
});
