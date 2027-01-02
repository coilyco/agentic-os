// What the reader shows of a seat's page: its rows, and the sandbox its source
// is drawn in. The source is the seat's own file, so it runs with no origin of its own.
import appCss from "../app.css?raw";
import controlsCss from "../brand/controls.css?raw";
import { brandedDocument, brandSheet } from "./brand-sheet";
import { viewDocument } from "./view-document";
import { isArtifactUrl } from "./open-external";
import { withLinkScript } from "./page-links";
import { withRefsScript } from "./page-refs";
import { withFormScript } from "./page-forms";
import { withUtcScript } from "./utc-page";
import type { SeatArtifact } from "./protocol";

/** The frame's `sandbox`. Never allow-same-origin: that would give a page our storage.
 *  allow-forms lets `submit` fire. The policy's form-action still stops any sending. */
export const PAGE_SANDBOX = "allow-scripts allow-forms";

/** The hosts the Artifact tool lets a page load from, so it behaves as written. */
export const PAGE_HOSTS = [
  "https://cdnjs.cloudflare.com",
  "https://cdn.jsdelivr.net",
  "https://unpkg.com",
  "https://cdn.tailwindcss.com",
  "https://code.jquery.com",
  "https://fonts.googleapis.com",
  "https://fonts.gstatic.com",
];

const BRAND = brandSheet(appCss, controlsCss);

/** The source: policy, links, refs (COI-6369), local times, forms (COI-5573), classes. */
export function pageDocument(html: string): string {
  const theme = typeof document !== "undefined" && document.documentElement.dataset.theme === "light" ? "light" : "dark";
  return brandedDocument(withFormScript(withUtcScript(withRefsScript(withLinkScript(viewDocument(html, { resourceDomains: PAGE_HOSTS }))))), BRAND, theme);
}

/** A page that calls window.claude reads and saves state a sandbox here does not have. */
export function readsLiveState(html: string): boolean {
  return /window\s*\.\s*claude\b/.test(html);
}

export interface PageRow {
  id: string;
  title: string;
  /** Who posted it, by name. */
  from: string;
  waiting: boolean;
  seatEnded: boolean;
  /** Its own state is on claude.ai, so the reader leads with the open button. */
  answerOnPage: boolean;
  /** Only an address that is a claude.ai artifact is offered. */
  openable: boolean;
  /** Kept by its host with a store, so it opens live with window.treehouse (COI-3760). */
  hosted: boolean;
}

interface Seat {
  id: string;
  identity: string;
}

/** Waiting pages first, then the rest in the order they arrived. */
export function pageRows(pages: readonly SeatArtifact[], sessions: readonly Seat[]): PageRow[] {
  const names = new Map(sessions.map((seat) => [seat.id, seat.identity]));
  const rows = pages.map((page, index) => ({
    index,
    row: {
      id: page.id,
      title: page.title || "A page",
      from: names.get(page.session) ?? page.session,
      waiting: page.waiting && !page.seatEnded,
      seatEnded: page.seatEnded,
      answerOnPage: page.origin !== "treehouse" && readsLiveState(page.html),
      openable: page.origin !== "treehouse" && isArtifactUrl(page.url),
      hosted: page.origin === "treehouse",
    } satisfies PageRow,
  }));
  return rows.sort((a, b) => Number(b.row.waiting) - Number(a.row.waiting) || a.index - b.index).map(({ row }) => row);
}

/** The line under a title: who posted it, and when that seat is gone, that it is. */
export function fromText(row: Pick<PageRow, "from" | "seatEnded">): string {
  return row.seatEnded ? `from ${row.from}, seat ended` : `from ${row.from}`;
}
