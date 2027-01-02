// The daemon's `Claude plan usage` widget (COI-6434), read as two bars instead of a tile.
// It words times in UTC, so the bars read `resets_at` and `runs_out_at` in local time.
import { widgetStatus, type Widget, type WidgetStatus } from "./widgets";

export const PLAN_USAGE_ID = "wg_claude_usage";
export const PLAN_USAGE_TITLE = "Claude plan usage";
/** The week turns amber from here, the same line the daemon's `warn` draws. */
export const WARN_AT = 80;

export interface UsageWindow {
  name: string;
  /** 0 through 100, or null when the daemon has no reading, which draws no bar. */
  percent: number | null;
  /** Local words, or "" when no reset time came. */
  resets: string;
}

export interface PlanUsage {
  week: UsageWindow;
  fiveHour: UsageWindow;
  warn: boolean;
  /** The daemon's pace words, with any run-out time put in local time. */
  pace: string;
}

type Fields = Record<string, unknown>;
const record = (raw: unknown): Fields => (raw && typeof raw === "object" && !Array.isArray(raw) ? (raw as Fields) : {});

export const isPlanUsage = (widget: Widget): boolean => widget.id === PLAN_USAGE_ID || (widget.builtin && widget.title === PLAN_USAGE_TITLE);

const WEEKDAYS = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

const dayStart = (time: number): number => {
  const then = new Date(time);
  return new Date(then.getFullYear(), then.getMonth(), then.getDate()).getTime();
};

/** `today 14:00`, `tomorrow 14:00`, `Fri 14:00` inside a week, else `Jan 9 14:00`. */
export function localWhen(time: number, now: number): string {
  const then = new Date(time);
  const clock = `${String(then.getHours()).padStart(2, "0")}:${String(then.getMinutes()).padStart(2, "0")}`;
  const days = Math.round((dayStart(time) - dayStart(now)) / 86_400_000);
  if (days === 0) return `today ${clock}`;
  if (days === 1) return `tomorrow ${clock}`;
  if (days > 1 && days < 7) return `${WEEKDAYS[then.getDay()]} ${clock}`;
  return `${MONTHS[then.getMonth()]} ${then.getDate()} ${clock}`;
}

const instant = (raw: unknown): number | null => {
  const time = typeof raw === "string" && raw ? Date.parse(raw) : NaN;
  return Number.isNaN(time) ? null : time;
};

function usageWindow(name: string, raw: unknown, now: number): UsageWindow {
  const each = record(raw);
  const percent = typeof each.percent === "number" && Number.isFinite(each.percent) ? Math.min(100, Math.max(0, each.percent)) : null;
  const resetsAt = instant(each.resets_at);
  return { name, percent, resets: resetsAt === null ? "" : `Resets ${localWhen(resetsAt, now)}` };
}

const line = (raw: unknown): string => (typeof raw === "string" ? raw.replace(/\p{Cc}+/gu, " ").trim().slice(0, 200) : "");

/** What the bars draw, or null when the data holds no reading for either window. */
export function planUsage(widget: Widget, now: number): PlanUsage | null {
  const data = record(widget.data);
  const week = usageWindow("Week", data.week, now);
  const fiveHour = usageWindow("5-hour", data["five_hour"], now);
  if (week.percent === null && fiveHour.percent === null) return null;
  const runsOut = instant(data["runs_out_at"]);
  return {
    week,
    fiveHour,
    warn: data.warn === true || (week.percent !== null && week.percent >= WARN_AT),
    pace: runsOut === null ? line(data.pace) : `At today's rate the week runs out around ${localWhen(runsOut, now)}`,
  };
}

/** The line under the bars. The tile's "newer Treehouse" words never apply here. */
export function usageStatus(widget: Widget, now: number): WidgetStatus {
  return widgetStatus({ ...widget, supported: true }, now, true);
}
