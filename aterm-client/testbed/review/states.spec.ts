// The review pass (COI-4128): each state the client can be in, reached on the mock
// daemon and shot at the width of this project. Nothing here asserts a look.
// `just aterm-client-review` runs it and builds the gallery.
// Walkthrough: the aterm-client skill's review-pass reference.
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import type { Page, TestInfo } from "@playwright/test";
import { card, expect, loadFonts, openSidebar, openSideTab, pickView, SEATS, seatEntry, test, viewButton, type Bed } from "../harness.ts";
import type { MockOptions, SessionSpec } from "../mock-daemon.ts";
import { ACCENT, ClaudeAsk, MULTI, recorded } from "../scenes.ts";

const GALLERY = fileURLToPath(new URL("./out/gallery", import.meta.url));
const SEATS_BUTTON = /Seats, starting a seat, hosts and settings/;
const MAC_APP = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko)";
const fixture = (path: string) => readFileSync(new URL(`../fixtures/${path}`, import.meta.url));

interface Reach {
  bed: Bed;
  page: Page;
  phone: boolean;
}

interface State {
  id: string;
  group: string;
  name: string;
  /** How the state is reached, in the gallery's words. */
  how: string;
  options?: MockOptions;
  userAgent?: string;
  /** Only this layout has the state. Other widths say so instead of a shot. */
  only?: "phone" | "wide";
  init?: (page: Page) => Promise<unknown>;
  reach: (r: Reach) => Promise<void>;
}

const seatSpec = (name: string, identity: string, extra: Partial<SessionSpec> = {}): SessionSpec => ({
  name,
  role: "eng-platform",
  identity,
  seat: "claude",
  ready: true,
  bracketed_paste: true,
  kai_drafting: false,
  pending: 0,
  scene: "claude-idle",
  ...extra,
});
const askFrame = (session: string, id = "ask-1") => ({
  type: "ask",
  ask: {
    id,
    session,
    header: "Scope",
    question: "Should the seat list keep its alerts pinned, or put them behind one button?",
    options: [
      { label: "Pinned", description: "Always visible, takes space." },
      { label: "Behind a button", description: "One tap away." },
    ],
    allow_other: true,
    multi: false,
  },
});
const TRANSCRIPT = [
  { id: "p1", kind: "prompt", text: "Why does the wrapped row hide the stripe?", at: "2026-11-10T21:00:00Z" },
  { id: "r1", kind: "reply", text: "I will read the component first.", at: "2026-11-10T21:00:02Z" },
  { id: "t1", kind: "tool", tool: { name: "Read", class: "read", summary: "Read Terminal.svelte", output: "654 lines", ok: true } },
  { id: "t2", kind: "tool", tool: { name: "Bash", class: "shell", summary: "Ran just aterm-client-gate", output: "gate line 1\ngate line 2\ngate line 3", ok: false } },
  { id: "r2", kind: "reply", text: "The stripe was placed by row number, which a folded row breaks.", complete: true, model: "claude-opus" },
  { id: "x1", kind: "peer", text: "[from eng-platform Beetle-Ox] Is the frame fixed?", from: { role: "eng-platform", identity: "Beetle-Ox" } },
  { id: "x2", kind: "reply", text: "Yes, the frame is fixed.", complete: true, for: "x1" },
  { id: "p2", kind: "prompt", text: "Thanks, carry on." },
  { id: "r3", kind: "reply", text: "Carrying on.", complete: true },
];
const DESK = fixture("desk-page.html").toString("utf8");
const deskPage = { id: "desk-1", title: "Desk", url: "https://claude.ai/artifact/desk-1", html: DESK, standing: true, waiting: true };

/** The app's device key plugin, as a page sees it, answering ready. */
const keyPlugin = (page: Page) =>
  page.addInitScript(() => {
    (window as unknown as { __TAURI__: unknown }).__TAURI__ = {
      core: {
        invoke: async (command: string) => {
          if (!command.startsWith("plugin:devicekey|")) return null;
          if (command.endsWith("status")) return { enrolled: true, key_id: "k1", biometric: "ready" };
          return { key_id: "k1", signature: "SIG" };
        },
      },
    };
  });

async function home(page: Page): Promise<void> {
  await page.goto("/");
  await loadFonts(page);
  await page.getByRole("tab", { name: /this Mac/ }).click();
}
async function overview(page: Page): Promise<void> {
  await home(page);
  await expect(page.getByRole("region", { name: "Seats", exact: true })).toBeVisible();
}

const G = {
  host: "Connection, host and lock",
  home: "Home and the seat list",
  seat: "An open seat",
  composer: "The composer",
  cards: "Cards and prompts",
  panel: "Side panel and its tabs",
  sheets: "Sheets, pages and dialogs",
};

const STATES: State[] = [
  // Connection, host and lock
  { id: "pick-a-host", group: G.host, name: "First launch, Pick a host", how: "A fresh browser with no host remembered.", reach: async ({ page }) => {
    await page.goto("/");
    await expect(page.getByRole("heading", { name: "Pick a host" })).toBeVisible();
  } },
  { id: "add-host", group: G.host, name: "Adding a host by name", how: "Pick a host, a tailnet name typed and Add host pressed. The name never resolves.", reach: async ({ page }) => {
    await page.goto("/");
    await page.getByLabel("Add a host by its tailnet name").fill("mac.example.ts.net");
    await page.getByRole("button", { name: "Add host" }).click();
    await page.waitForTimeout(1500);
  } },
  { id: "host-unreachable", group: G.host, name: "Host is not answering", how: "The daemon refuses every dial, and the page opens on its host.", reach: async ({ bed, page }) => {
    bed.mock.dials("refuse");
    await home(page);
    await expect(page.getByRole("heading", { name: /is not answering/ })).toBeVisible();
  } },
  { id: "link-reconnecting", group: G.host, name: "Reconnecting over an open seat", how: "A seat is open, then the daemon drops every socket and refuses new dials, on a faked clock as the reconnect journey runs it.", init: (page) => page.clock.install(), reach: async ({ bed, page }) => {
    await bed.openSeat(SEATS.imp);
    await page.clock.pauseAt(new Date(Date.now() + 5000));
    bed.mock.dials("refuse");
    bed.mock.dropClients();
    const banner = page.locator(".link[data-state=\"reconnecting\"]").first();
    for (let left = 60; left > 0 && !(await banner.isVisible()); left -= 1) await page.clock.runFor(1000);
    await page.clock.resume();
    await expect(banner).toBeVisible();
  } },
  { id: "locked-host", group: G.host, name: "Locked, read only host page", how: "The daemon says this device may not type until it unlocks.", options: { lock: true }, reach: async ({ page }) => {
    await home(page);
    await expect(page.getByText(/Read only/).first()).toBeVisible();
  } },
  { id: "locked-seat", group: G.host, name: "Locked, a seat open read only", how: "Locked as above, then a seat opened. The composer gives way to the unlock.", options: { lock: true }, reach: async ({ page }) => {
    await home(page);
    await seatEntry(page, SEATS.imp.name).click();
    await expect(page.locator(".xterm-rows")).toBeVisible();
  } },
  { id: "mac-unlock", group: G.host, name: "Locked in the Mac app, Touch ID", how: "Locked, with the Mac app's user agent and a key plugin that answers ready (COI-4111).", options: { lock: true }, userAgent: MAC_APP, init: keyPlugin, reach: async ({ page }) => {
    await page.goto("/");
    await page.getByRole("tab", { name: /this Mac/ }).click();
    await expect(page.getByRole("button", { name: "Unlock with Touch ID" }).first()).toBeVisible();
  } },

  // Home and the seat list
  { id: "overview", group: G.home, name: "Seat overview, one seat asking", how: "The four fixture seats, one of them holding a question.", reach: async ({ bed, page }) => {
    await overview(page);
    bed.mock.push(askFrame(SEATS.beetle.id));
    await expect(page.getByRole("heading", { name: /^Needs you/ })).toBeVisible();
  } },
  { id: "overview-empty", group: G.home, name: "Seat overview, nothing running", how: "A host with no seats at all.", options: { sessions: [] }, reach: async ({ page }) => {
    await home(page);
    await page.waitForTimeout(800);
  } },
  { id: "overview-crowded", group: G.home, name: "Twenty seats, three waiting", how: "Twenty seats, two holding a question and one with a page waiting, as COI-3342.", options: { sessions: [seatSpec(SEATS.imp.id, SEATS.imp.name, { role: "frontend-eng" }), ...Array.from({ length: 19 }, (_, n) => seatSpec(`eng-platform-seat-${n + 1}`, `Seat-${n + 1}`))], artifacts: true }, reach: async ({ bed, page }) => {
    await overview(page);
    bed.mock.push(askFrame("eng-platform-seat-3", "ask-3"));
    bed.mock.push(askFrame("eng-platform-seat-7", "ask-7"));
    bed.mock.addArtifact("eng-platform-seat-9", { ...deskPage, id: "page-9", title: "Plan" });
    await expect(page.getByRole("heading", { name: /^Needs you/ })).toBeVisible();
  } },
  { id: "overview-pinned-dead", group: G.home, name: "Pinned roles and dead seats", how: "Two roles pinned by default and eight dead seats to reopen (COI-4027 without the lock).", options: { pinnedRoles: ["prod-director", "frontend-eng"], deadSeats: 8 }, reach: async ({ page }) => {
    await overview(page);
    await expect(page.getByRole("heading", { name: /^Dead/ }).first()).toBeVisible();
  } },
  { id: "overview-page-waiting", group: G.home, name: "A page waiting on the overview", how: "A seat left a page with waiting set, which leads the overview.", options: { artifacts: true }, reach: async ({ bed, page }) => {
    await overview(page);
    bed.mock.addArtifact(SEATS.beetle.id, deskPage);
    await expect(page.getByRole("button", { name: /^Desk, from / }).first()).toBeVisible();
  } },
  { id: "seat-search", group: G.home, name: "Search every seat", how: "The overview's search field, with two seats matching.", options: { transcript: true, transcriptSearch: true, transcriptSearchAll: true }, reach: async ({ bed, page }) => {
    bed.mock.setTranscript(SEATS.beetle.id, [{ id: "b1", kind: "prompt", text: "Move the lighthouse backups first.", at: new Date(Date.now() - 2 * 24 * 3600_000).toISOString() }]);
    bed.mock.setTranscript(SEATS.imp.id, [{ id: "i1", kind: "reply", text: "The lighthouse page is done.", complete: true, at: new Date(Date.now() - 5 * 60_000).toISOString() }]);
    await overview(page);
    await page.getByRole("searchbox", { name: "Search every seat's transcript" }).fill("lighthouse");
    await expect(page.locator(".seat-search [role=status]")).toContainText("match");
  } },
  { id: "overview-light", group: G.home, name: "Seat overview, light theme", how: "The overview with the device in light mode.", reach: async ({ page }) => {
    await page.emulateMedia({ colorScheme: "light" });
    await overview(page);
  } },
  { id: "logo", group: G.home, name: "The logo screen", how: "The overview's byline pressed.", reach: async ({ page }) => {
    await overview(page);
    await page.getByRole("button", { name: /^Treehouse by coilyco\. Logo screen/ }).click();
    await expect(page.getByRole("region", { name: "Treehouse" })).toBeVisible();
  } },
  { id: "phone-menu", group: G.home, name: "The seat switcher sheet over a seat", how: "A seat open, then the Seats button in the phone bar.", only: "phone", reach: async ({ bed, page }) => {
    await bed.openSeat(SEATS.imp);
    await page.getByRole("button", { name: SEATS_BUTTON }).click();
  } },
  { id: "launch-panel", group: G.home, name: "Start a seat for a role", how: "A role picked in the seat list, with its harness buttons.", reach: async ({ bed, page, phone }) => {
    await bed.openSeat(SEATS.beetle);
    if (phone) await page.getByRole("button", { name: SEATS_BUTTON }).click();
    await page.getByRole("button", { name: "Start a seat" }).click();
    await page.locator("#tab-role-frontend-eng").click();
    await expect(page.getByRole("group", { name: "Launch on a harness" })).toBeVisible();
  } },
  { id: "launch-starting", group: G.home, name: "A seat starting", how: "Launch pressed, with the daemon slow to list the new seat.", options: { launchDelayMs: 8000 }, reach: async ({ bed, page, phone }) => {
    await bed.openSeat(SEATS.beetle);
    if (phone) await page.getByRole("button", { name: SEATS_BUTTON }).click();
    await page.getByRole("button", { name: "Start a seat" }).click();
    await page.locator("#tab-role-frontend-eng").click();
    await page.getByRole("button", { name: "Launch on claude" }).click();
    await page.waitForTimeout(800);
  } },
  { id: "close-confirm", group: G.home, name: "Close a seat, asking first", how: "A fully idle seat's Close pressed, before the answer.", options: { sessions: [seatSpec(SEATS.imp.id, SEATS.imp.name, { role: "frontend-eng", state: "busy", scene: "claude-working" }), seatSpec("eng-platform-calm0001", "Calm-Ox", { state: "idle", ref: "calm0001", background: 0 })] }, reach: async ({ bed, page, phone }) => {
    await bed.openSeat(SEATS.imp);
    if (phone) await page.getByRole("button", { name: SEATS_BUTTON }).click();
    await page.getByRole("button", { name: "Close Calm-Ox" }).click();
    await expect(page.getByRole("button", { name: "Close it" })).toBeVisible();
  } },
  { id: "settings", group: G.home, name: "Settings", how: "Settings from the home screen.", reach: async ({ page }) => {
    await overview(page);
    await page.getByRole("region", { name: "Seats", exact: true }).getByRole("button", { name: "Settings", exact: true }).click();
    await expect(page.getByRole("region", { name: "Settings" })).toBeVisible();
  } },
  { id: "roles", group: G.home, name: "Roles", how: "Roles from the home screen.", reach: async ({ page }) => {
    await overview(page);
    await page.getByRole("region", { name: "Seats", exact: true }).getByRole("button", { name: "Roles", exact: true }).click();
    await page.waitForTimeout(500);
  } },

  // An open seat
  { id: "seat-working", group: G.seat, name: "A seat working", how: "Imp-Dragonfly open, its harness mid-turn. Each width's own default view.", reach: async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
  } },
  { id: "seat-idle", group: G.seat, name: "A seat idle at its prompt", how: "Beetle-Ox open, its turn finished.", reach: async ({ bed }) => {
    await bed.openSeat(SEATS.beetle);
  } },
  { id: "view-focus", group: G.seat, name: "Focus view", how: "A transcript with prompts, replies, tools and a peer message, in Focus.", options: { transcript: true }, reach: async ({ bed, page }) => {
    bed.mock.setTranscript(SEATS.imp.id, TRANSCRIPT);
    await bed.openSeat(SEATS.imp);
    await pickView(page, "Focus");
  } },
  { id: "view-verbose", group: G.seat, name: "Verbose view", how: "The same transcript in Verbose, tool steps open.", options: { transcript: true }, reach: async ({ bed, page }) => {
    bed.mock.setTranscript(SEATS.imp.id, TRANSCRIPT);
    await bed.openSeat(SEATS.imp);
    await pickView(page, "Verbose");
  } },
  { id: "view-picker", group: G.seat, name: "The View picker open", how: "The View button in the seat sidebar, pressed.", options: { transcript: true }, reach: async ({ bed, page }) => {
    bed.mock.setTranscript(SEATS.imp.id, TRANSCRIPT);
    await bed.openSeat(SEATS.imp);
    await openSidebar(page);
    await viewButton(page).click();
    await expect(page.getByRole("dialog", { name: "View" })).toBeVisible();
  } },
  { id: "transcript-empty", group: G.seat, name: "A transcript with nothing in it", how: "A seat whose transcript holds no items, in Default.", options: { transcript: true }, reach: async ({ bed, page }) => {
    bed.mock.setTranscript(SEATS.imp.id, []);
    await bed.openSeat(SEATS.imp);
    await pickView(page, "Default");
  } },
  { id: "transcript-refused", group: G.seat, name: "Transcript refused by the host", how: "Focus stored as the view, and the host says the transcript is in a format it cannot read, so the screen shows instead.", options: { transcript: true }, init: (page) => page.addInitScript(() => localStorage.setItem("aterm.seat-view-default.v1", "focus")), reach: async ({ bed, page }) => {
    bed.mock.refuseTranscript(SEATS.imp.id, "unreadable_format");
    await bed.openSeat(SEATS.imp);
    await expect(page.locator(".fallback")).toBeVisible();
  } },
  { id: "seat-degraded", group: G.seat, name: "A seat started degraded", how: "A seat whose launch skipped two agent-compose steps.", options: { sessions: [seatSpec(SEATS.imp.id, SEATS.imp.name, { role: "frontend-eng", degraded: ["skills", "mcp"] })] }, reach: async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
  } },
  { id: "menu-card", group: G.seat, name: "The resume picker as a card", how: "The daemon reads the harness's resume picker on screen.", reach: async ({ bed, page }) => {
    await bed.openSeat(SEATS.imp);
    bed.mock.setScene(SEATS.imp.id, recorded("resume-picker"));
    bed.mock.patchSession(SEATS.imp.id, { tui: "resume_picker" });
    await expect(card(page).getByRole("heading", { name: "Resume a conversation" })).toBeVisible();
  } },

  // The composer
  { id: "composer-draft", group: G.composer, name: "A draft in the composer", how: "Four lines typed into an idle seat's composer.", reach: async ({ bed, page }) => {
    await bed.openSeat(SEATS.beetle);
    await page.locator("#composer-input").fill("run the gate again\nthen read the diff\nand tell me which step is next\nbefore you push");
  } },
  { id: "composer-image", group: G.composer, name: "A draft with an image attached", how: "The host takes images, and one is attached with a line of text.", options: { images: true }, reach: async ({ bed, page }) => {
    await bed.openSeat(SEATS.beetle);
    await page.locator("#composer-input").fill("this is the screen I mean");
    await page.locator('form.composer input[type="file"]').setInputFiles({ name: "frame1.png", mimeType: "image/png", buffer: fixture("media/frame1.png") });
    await page.waitForTimeout(800);
  } },

  // Cards and prompts
  { id: "ask-card", group: G.cards, name: "A seat's question card", how: "A seat calls ask_choice with two options and room for its own answer.", reach: async ({ bed, page }) => {
    await bed.openSeat(SEATS.imp);
    bed.mock.push(askFrame(SEATS.imp.id));
    await expect(card(page)).toBeVisible();
  } },
  { id: "ask-card-typed", group: G.cards, name: "Question card, typing an answer", how: "Something else pressed, and an answer typed.", reach: async ({ bed, page }) => {
    await bed.openSeat(SEATS.imp);
    bed.mock.push(askFrame(SEATS.imp.id));
    await card(page).getByRole("button", { name: /Something else/ }).click();
    await page.getByLabel("Your own answer").fill("Behind a button, with a count on it");
  } },
  { id: "native-choice", group: G.cards, name: "Harness question as a card", how: "Claude Code draws its own one-question menu, and the client makes it a card.", reach: async ({ bed, page }) => {
    await bed.openSeat(SEATS.imp);
    bed.mock.setScene(SEATS.imp.id, new ClaudeAsk([ACCENT]));
    await expect(card(page)).toBeVisible();
  } },
  { id: "native-choice-multi", group: G.cards, name: "Harness questions, three in a row", how: "Claude Code asks three questions, the first on screen with its tab bar.", reach: async ({ bed, page }) => {
    await bed.openSeat(SEATS.imp);
    bed.mock.setScene(SEATS.imp.id, new ClaudeAsk(MULTI));
    await expect(card(page)).toBeVisible();
  } },
  { id: "approval", group: G.cards, name: "An approval asked of this device", how: "A seat asks for a guarded action, and the app brings it up first (COI-3960). The countdown is live.", options: { approvals: true }, init: keyPlugin, reach: async ({ bed, page }) => {
    bed.mock.openApproval({ id: "ap1" });
    await home(page);
    await expect(page.getByRole("alertdialog", { name: "Approve passkey enroll?" })).toBeVisible();
  } },

  // Side panel and its tabs
  { id: "sidebar", group: G.panel, name: "The seat sidebar open", how: "A seat open and its sidebar button pressed: settings and tabs.", reach: async ({ bed, page }) => {
    await bed.openSeat(SEATS.imp);
    await openSidebar(page);
  } },
  { id: "messages-tab", group: G.panel, name: "Messages tab", how: "Two peer messages delivered to the seat, one long.", reach: async ({ bed, page }) => {
    await bed.openSeat(SEATS.imp);
    const message = (id: string, text: string) => ({ type: "message", message: { id, from: "eng-platform Beetle-Ox", target: "frontend-eng", session: SEATS.imp.id, state: "delivered", text } });
    bed.mock.push(message("long-1", Array.from({ length: 12 }, (_, i) => `Step ${i + 1}: run the gate and say which step is next.`).join("\n")));
    bed.mock.push(message("short-1", "Run the gate."));
    await openSideTab(page, "Messages");
  } },
  { id: "browser-tab", group: G.panel, name: "Browser tab", how: "The seat's agent has a page loaded in the shared browser. No frame is streamed by the mock.", reach: async ({ bed, page }) => {
    bed.mock.loadPage(SEATS.beetle.id, { url: "https://example.com/", title: "Example Domain" });
    await bed.openSeat(SEATS.beetle);
    await openSideTab(page, "Browser");
  } },
  { id: "terminal-staged", group: G.panel, name: "Terminal tab with a staged command", how: "A seat stages a command in a shell beside it, which comes forward with its note.", reach: async ({ bed, page }) => {
    await bed.openSeat(SEATS.griffin);
    const body = "just aterm-client-gate";
    const terminal = bed.mock.addTerminal(SEATS.griffin.id, { render: () => [`$ ${body}`] });
    bed.mock.push({ type: "staged", session: terminal, label: SEATS.griffin.id, body, text: "Run the gate before the merge." });
    await expect(page.getByRole("region", { name: "A command Griffin-Goose staged" })).toBeVisible();
  } },
  { id: "files-tab", group: G.panel, name: "Files tab, an image shared", how: "The seat shares an image, and its chip opens the Files tab.", options: { media: true }, reach: async ({ bed, page }) => {
    await bed.openSeat(SEATS.imp);
    bed.mock.shareMedia(SEATS.imp.id, { name: "frame1.png", mime: "image/png", kind: "image", bytes: fixture("media/frame1.png") });
    await page.getByRole("button", { name: /shared \d+ files?/ }).click();
    await expect(page.getByRole("region", { name: "Files Imp-Dragonfly shared" })).toBeVisible();
  } },

  // Sheets, pages and dialogs
  { id: "media-viewer", group: G.sheets, name: "Media viewer, a sequence", how: "Three frames shared, Pop out pressed from the Files tab.", options: { media: true }, reach: async ({ bed, page }) => {
    await bed.openSeat(SEATS.imp);
    for (const name of ["frame1.png", "frame2.jpg", "frame3.jpg"]) bed.mock.shareMedia(SEATS.imp.id, { name, mime: name.endsWith("png") ? "image/png" : "image/jpeg", kind: "image", bytes: fixture(`media/${name}`) });
    await page.getByRole("button", { name: /shared \d+ files?/ }).click();
    await page.getByRole("region", { name: "Files Imp-Dragonfly shared" }).getByRole("button", { name: /^Pop out / }).first().click();
    await expect(page.getByRole("dialog", { name: "Shared by Imp-Dragonfly" })).toBeVisible();
  } },
  { id: "page-reader", group: G.sheets, name: "A seat's page open", how: "The waiting page on the overview, opened.", options: { artifacts: true }, reach: async ({ bed, page }) => {
    await overview(page);
    bed.mock.addArtifact(SEATS.beetle.id, deskPage);
    await page.getByRole("button", { name: /^Desk, from / }).first().click();
    await expect(page.getByRole("dialog")).toBeVisible();
    await page.waitForTimeout(800);
  } },
  { id: "feedback-sheet", group: G.sheets, name: "Feedback sheet", how: "Send feedback from the seat sidebar, a note typed and a screenshot added.", options: { feedback: true, version: "aos-v0.733.0" }, reach: async ({ bed, page }) => {
    await bed.openSeat(SEATS.imp);
    await openSidebar(page);
    await page.locator("aside.panel").getByRole("button", { name: /Send feedback/ }).click();
    await page.getByLabel("What should change on this screen?").fill("the send button is cut off");
    await page.locator('dialog input[type="file"]').setInputFiles({ name: "shot.png", mimeType: "image/png", buffer: fixture("media/frame1.png") });
  } },
];

/** States the pass does not shoot, each with its reason. The gallery lists them. */
const SKIPPED = [
  { name: "Checking a host", why: "Shows for a moment on first load and is gone before a shot settles." },
  { name: "Reconnecting, resting after an hour", why: "Needs an hour of tries on a faked clock. The reconnect journey reaches it. Worth adding next pass." },
  { name: "Link restored, is back", why: "A five second notice after a reconnect. Timing makes the shot flaky." },
  { name: "A newer build, Reload", why: "The mock never announces a newer client build." },
  { name: "Passkey ceremony and enroll code", why: "Only the hosted Treehouse build can run a passkey, and the enroll code needs the app's key plugin. The Mac unlock above stands in." },
  { name: "Device key enroll and resume on Android", why: "Native app plugins and chrome. The page can fake the plugin, but not the app's insets or system sheets. The emulator lane is the place." },
  { name: "Account pages, sign-in, broker offline, sign-out", why: "Need the hosted build (dist-treehouse) with routed accounts and broker stubs. A follow-up can add them." },
  { name: "MCP App views", why: "The mock never lists the mcp-apps feature, so the Views tab only says the host does not forward them." },
  { name: "Machine kind picker", why: "Needs a host-kind feature the mock does not have." },
  { name: "Usage limit rows and failed launches", why: "The mock never sends a limit or a failed launch. They would need new mock fields." },
  { name: "Login card", why: "Needs a scene drawing the harness's login menu, which the bed has no capture of." },
  { name: "Pending and unsent sends", why: "Reached on a stepped page clock in the pending-send journey. Racy to shoot at three widths." },
  { name: "Composer waits for an answer", why: "The question card covers the composer at every width, so the shot reads as the card." },
  { name: "Install Treehouse card", why: "Shows on a browser timer and beforeinstallprompt, which headless Chromium does not fire." },
  { name: "Dictation, share target, save file", why: "Android app plugins with system UI the page does not draw." },
  { name: "Landscape reading rail", why: "A phone held sideways is its own layout. This pass is three portrait widths. The testbed's landscape projects cover it." },
  { name: "Toasts, notify chime, opened-page card", why: "Short-lived notices, each covered by its own journey." },
];

mkdirSync(join(GALLERY, "shots"), { recursive: true });
mkdirSync(join(GALLERY, "meta"), { recursive: true });
const groupIds = new Map(Object.values(G).map((group, i) => [group, `g${i + 1}`]));
writeFileSync(
  join(GALLERY, "states.json"),
  JSON.stringify({ shot: STATES.map(({ id, group, name, how }) => ({ id, group, group_id: groupIds.get(group), name, how })), skipped: SKIPPED }, null, 2),
);

const widthOf = (info: TestInfo) => info.project.metadata.width as number;
type Edges = { top: number; bottom: number; topWhat: string; bottomWhat: string };
const meta = (info: TestInfo, id: string, body: { ok: boolean; note?: string; edges?: Edges }) =>
  writeFileSync(join(GALLERY, "meta", `${id}-${widthOf(info)}.json`), JSON.stringify(body));

/** Gap from each screen edge to the nearest text or control, a measurement and not a
 * verdict (COI-4138). The build stamp is left out, since COI-4087 moves it. */
const measureEdges = (page: Page): Promise<Edges> =>
  page.evaluate(() => {
    const height = window.innerHeight;
    const name = (el: Element) => (el.getAttribute("aria-label") || el.textContent || el.tagName).trim().replace(/\s+/g, " ").slice(0, 40);
    // A scroller with more to show that way runs off the edge on purpose.
    const scrolls = (el: Element, side: "top" | "bottom") => {
      for (let at = el.parentElement; at; at = at.parentElement) {
        const { overflowY } = getComputedStyle(at);
        if (!/auto|scroll/.test(overflowY) || at.scrollHeight <= at.clientHeight + 1) continue;
        if (side === "top" ? at.scrollTop > 0 : at.scrollTop + at.clientHeight < at.scrollHeight - 1) return true;
      }
      const page = document.scrollingElement!;
      return side === "top" ? page.scrollTop > 0 : page.scrollTop + page.clientHeight < page.scrollHeight - 1;
    };
    let top = { gap: height, what: "" };
    let bottom = { gap: height, what: "" };
    for (const el of document.querySelectorAll("body *")) {
      if (el.closest(".build-stamp")) continue;
      const own = [...el.childNodes].some((node) => node.nodeType === 3 && node.textContent!.trim());
      if (!own && !el.matches("button, a, input, textarea, select, img, svg, [role=button]")) continue;
      const style = getComputedStyle(el);
      if (style.visibility === "hidden" || style.opacity === "0") continue;
      const box = el.getBoundingClientRect();
      if (box.width < 2 || box.height < 2 || box.top < 0 || box.bottom > height) continue;
      if (box.top < top.gap && !scrolls(el, "top")) top = { gap: box.top, what: name(el) };
      if (height - box.bottom < bottom.gap && !scrolls(el, "bottom")) bottom = { gap: height - box.bottom, what: name(el) };
    }
    // -1: everything near that edge belongs to a scroller with more to show.
    const px = (side: { gap: number; what: string }) => (side.what ? Math.round(side.gap) : -1);
    return { top: px(top), bottom: px(bottom), topWhat: top.what, bottomWhat: bottom.what };
  });

/** Settle as the testbed's step does, then shoot a light JPEG at CSS pixels. */
async function shoot(bed: Bed, info: TestInfo, id: string): Promise<Edges> {
  await loadFonts(bed.page);
  await bed.page.mouse.move(0, 0);
  await expect.poll(() => bed.mock.idleMs(), { timeout: 10000 }).toBeGreaterThan(500);
  await bed.page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))));
  await bed.page.waitForTimeout(700);
  await bed.page.screenshot({ path: join(GALLERY, "shots", `${id}-${widthOf(info)}.jpg`), type: "jpeg", quality: 72, scale: "css" });
  return measureEdges(bed.page);
}

for (const state of STATES) {
  test.describe(state.id, () => {
    if (state.options) test.use({ mockOptions: state.options });
    if (state.userAgent) test.use({ userAgent: state.userAgent });

    test(state.name, async ({ bed }, info) => {
      const phone = info.project.metadata.kind === "phone";
      if ((state.only === "phone" && !phone) || (state.only === "wide" && phone)) {
        meta(info, state.id, { ok: false, note: state.only === "phone" ? "Phone only. Wider screens keep the seat list beside the seat." : "Wide screens only." });
        test.skip(true, "not this layout");
      }
      try {
        await state.init?.(bed.page);
        await state.reach({ bed, page: bed.page, phone });
        const edges = await shoot(bed, info, state.id);
        meta(info, state.id, { ok: true, edges });
      } catch (error) {
        const first = String((error as Error).message ?? error).split("\n")[0]!.replace(/\u001b\[[0-9;]*m/g, "");
        meta(info, state.id, { ok: false, note: `The pass could not reach it: ${first}` });
        throw error;
      }
    });
  });
}
