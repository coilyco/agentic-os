/** A run of text. `local` set means `raw` is a UTC time, and these are its words. */
export interface UtcPart {
  raw: string;
  local?: string;
}

/** A zone and a locale, for a test. Unset is the device's. */
export interface UtcOptions {
  timeZone?: string;
  locale?: string;
}

export function splitUtc(text: string, anchor: number, options?: UtcOptions): UtcPart[];
export const UTC_CSS: string;
export function toggleUtc(event: Event): void;
export function utcElement(doc: Document, part: Required<UtcPart>): HTMLSpanElement;
export function watchUtc(doc: Document, anchor: number, options?: UtcOptions): void;
