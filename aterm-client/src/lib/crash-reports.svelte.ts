// The Windows app's crash reports (COI-5644). Nothing is sent until the person says yes.
import { captureMessage, close } from "@sentry/svelte";
import { initCrashReporting } from "./crash";

type Invoke = (command: string) => Promise<unknown>;

const CHOICE = "aterm.crash-reports.v1";
const DSN = import.meta.env.VITE_TREEHOUSE_APP_SENTRY_DSN;

export const crashReports = $state({ available: false, on: false, ask: false });

let dsn = "";

function stored(): string | null {
  try {
    return localStorage.getItem(CHOICE);
  } catch {
    return null;
  }
}

function send([kind, text]: [string, string]): void {
  if (kind === "panic") captureMessage(`panic: ${text}`, "fatal");
  else captureMessage("The previous run was cut off with no exit line", { level: "info", extra: { run: text } });
}

/** Only the Windows app hands over a report, and only its build names a DSN. */
export async function loadCrashReports(built: string | undefined = DSN): Promise<void> {
  const invoke = (globalThis as { __TAURI__?: { core?: { invoke?: unknown } } }).__TAURI__?.core?.invoke;
  if (!built || typeof invoke !== "function") return;
  let report: unknown;
  try {
    // Always taken, so one from before a yes is dropped and never sent later.
    report = await (invoke as Invoke)("take_crash_report");
  } catch {
    return;
  }
  dsn = built;
  const choice = stored();
  crashReports.available = true;
  crashReports.ask = choice === null;
  crashReports.on = choice === "on" && initCrashReporting(dsn, { inApp: true });
  if (crashReports.on && Array.isArray(report)) send(report as [string, string]);
}

export function chooseCrashReports(on: boolean): void {
  try {
    localStorage.setItem(CHOICE, on ? "on" : "off");
  } catch {
    // Storage can be off. The question then comes back at the next start.
  }
  crashReports.ask = false;
  if (on === crashReports.on) return;
  if (on) {
    crashReports.on = initCrashReporting(dsn, { inApp: true });
  } else {
    crashReports.on = false;
    void close(2000);
  }
}
