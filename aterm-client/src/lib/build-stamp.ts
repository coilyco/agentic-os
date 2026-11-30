// A build stamp in the top left of every screen until v1, so a screenshot names its
// build (COI-4028), in a row of its own (COI-4087). Set this to false to drop both.
export const SHOW_BUILD_STAMP = true;

/** The stamp's line height, and the row reserved for it under the top inset. */
export const STAMP_ROW = "14px";

/** Reserves the stamp's row as --stamp-row, which --top-clear adds to the top inset. */
export function reserveStampRow(root: { style: { setProperty(name: string, value: string): void } }, shown = SHOW_BUILD_STAMP): void {
  root.style.setProperty("--stamp-row", shown ? STAMP_ROW : "0px");
}

/** A commit time in UTC to the minute ("2026-11-30 16:58Z"), or "" unparsed. */
export function stampTime(iso: string): string {
  const at = new Date(iso);
  if (!iso || Number.isNaN(at.getTime())) return "";
  return `${at.toISOString().slice(0, 16).replace("T", " ")}Z`;
}

/** "client sha // daemon version // commit time", leaving out a part nobody knows. */
export function stampText(build: string, daemon: string | undefined, time = ""): string {
  return [build, daemon, time].filter(Boolean).join(" // ");
}
