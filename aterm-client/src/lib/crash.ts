// Sentry for uncaught errors, unhandled rejections and page-load traces, with
// user-data keys and url hosts scrubbed from both.
import * as Sentry from "@sentry/svelte";
import type { Breadcrumb, ErrorEvent, Event } from "@sentry/svelte";

const TRACES_SAMPLE_RATE = 1.0;
const SCRUBBED = "[Filtered]";

// Names that hold terminal traffic, peer messages, or credentials.
export const USER_DATA_KEYS = new Set([
  "data",
  "input",
  "output",
  "text",
  "content",
  "body",
  "payload",
  "prompt",
  "command",
  "args",
  "keys",
  "token",
  "password",
  "authorization",
  "cookie",
]);

export function scrub(value: unknown, depth = 0): unknown {
  if (depth > 8 || value === null || typeof value !== "object") return value;
  if (Array.isArray(value)) return value.map((item) => scrub(item, depth + 1));
  const out: Record<string, unknown> = {};
  for (const [key, item] of Object.entries(value as Record<string, unknown>)) {
    out[key] = USER_DATA_KEYS.has(key.toLowerCase()) ? SCRUBBED : scrub(item, depth + 1);
  }
  return out;
}

// The authority (userinfo, host, port) of any scheme://, so a daemon's tailnet
// address never leaves the device. Path, query, fragment and method stay.
const URL_AUTHORITY = /\b([a-z][a-z0-9+.-]*:\/\/)[^\s/?#"'<>)]+/gi;
const HOST = "[host]";
const URL_DEPTH = 32;
// A signed page link is its own credential: whoever holds the signature reads the page.
const PAGE_SIGNATURE = /(\/s\/\d+\/)[A-Za-z0-9_-]{43}(?![A-Za-z0-9_-])/g;

export function scrubUrl(text: string): string {
  return text.replace(URL_AUTHORITY, `$1${HOST}`).replace(PAGE_SIGNATURE, `$1${SCRUBBED}`);
}

// Every string, at any depth, so a url under any key or in a stack frame is covered.
// Past the depth cap a value is dropped, so nothing deep can carry a host through.
export function scrubUrls<T>(value: T): T {
  return mapStrings(value, scrubUrl);
}

function mapStrings<T>(value: T, clean: (text: string) => string, depth = 0): T {
  if (typeof value === "string") return clean(value) as T;
  if (value === null || typeof value !== "object") return value;
  if (depth > URL_DEPTH) return SCRUBBED as T;
  if (Array.isArray(value)) return value.map((item) => mapStrings(item, clean, depth + 1)) as T;
  const out: Record<string, unknown> = {};
  for (const [key, item] of Object.entries(value as Record<string, unknown>)) out[key] = mapStrings(item, clean, depth + 1);
  return out as T;
}

// Desktop extras: a query can hold the sign-in code, a home folder a name (COI-5644).
// Over-scrubbing up to the next separator is fine.
const QUERY = /\b([a-z][a-z0-9+.-]*:\/{1,3}[^\s?#"'<>)]*)[?#][^\s"'<>)]*/gi;
const HOME_FOLDER = /([a-z]:(?:\\+|\/)Users(?:\\+|\/)|(?<![\w\]])\/(?:Users|home)\/)[^\\/"'<>\r\n]+/gi;

export function scrubAppText(text: string): string {
  return scrubUrl(text.replace(QUERY, "$1")).replace(HOME_FOLDER, `$1${SCRUBBED}`);
}

export function beforeBreadcrumb(input: Breadcrumb): Breadcrumb {
  const crumb = scrubUrls(input);
  return crumb.data ? { ...crumb, data: scrub(crumb.data) as Breadcrumb["data"] } : crumb;
}

// Only the parts that can carry user data are scrubbed, so the exception stays readable.
function scrubEvent<T extends Event>(event: T): T {
  if (event.request) event.request = scrub(event.request) as Event["request"];
  if (event.extra) event.extra = scrub(event.extra) as Event["extra"];
  if (event.contexts) event.contexts = scrub(event.contexts) as Event["contexts"];
  if (event.breadcrumbs) event.breadcrumbs = event.breadcrumbs.map(beforeBreadcrumb);
  return scrubUrls(event);
}

export function beforeSend(event: ErrorEvent): ErrorEvent {
  return scrubEvent(event);
}

// Span attributes that hold a bare host or a query, which no url pattern catches.
const SPAN_DROP = /^(server\.|net\.|url\.domain$|http\.host$)|(^|\.)(query|fragment)$/;

function withoutQuery(text: string): string {
  return /^([A-Z]+ )?([a-z][a-z0-9+.-]*:\/\/|\/)/i.test(text) ? text.split("?")[0]! : text;
}

function scrubAttributes<T extends object>(data: T): T {
  const kept = Object.entries(data)
    .filter(([key]) => !SPAN_DROP.test(key))
    .map(([key, item]) => [key, typeof item === "string" ? withoutQuery(item) : item]);
  return scrub(Object.fromEntries(kept)) as T;
}

export function beforeSendTransaction<T extends Event>(event: T): T {
  for (const span of event.spans ?? []) {
    span.data = scrubAttributes(span.data);
    if (span.description) span.description = withoutQuery(span.description);
  }
  // Taken before scrubEvent, where "data" is itself a user-data key.
  const data = event.contexts?.trace?.data;
  // A timing trace needs neither, and both repeat urls with their queries.
  delete event.breadcrumbs;
  delete event.request?.headers?.["Referer"];
  if (event.request?.url) event.request.url = withoutQuery(event.request.url);
  const out = scrubEvent(event);
  if (data && out.contexts?.trace) out.contexts.trace.data = scrubUrls(scrubAttributes(data));
  return out;
}

// An installed app reports crashes only: no traces, and the stricter scrub (COI-5644).
export function initCrashReporting(dsn: string | undefined, { inApp = false } = {}): boolean {
  if (!dsn) return false;
  try {
    // Default integrations stay on for annotation. None of them turns a handled
    // error or a console line into an event, and no replay is added.
    Sentry.init({
      dsn,
      sendDefaultPii: false,
      // Interaction spans go out on their own and name the element's labels.
      integrations: inApp ? [] : [Sentry.browserTracingIntegration({ enableInp: false })],
      tracesSampleRate: inApp ? 0 : TRACES_SAMPLE_RATE,
      // No sentry-trace headers: no daemon reads them.
      tracePropagationTargets: [],
      beforeSend: inApp ? (event: ErrorEvent) => mapStrings(beforeSend(event), scrubAppText) : beforeSend,
      beforeSendTransaction,
      beforeBreadcrumb,
    });
    return true;
  } catch (error) {
    // The name only: a DSN parse error can carry the DSN.
    console.warn(`Sentry initialization failed (${(error as Error).name}); continuing`);
    return false;
  }
}
