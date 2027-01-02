import { expect, it } from "vitest";
import { isPlanUsage, localWhen, planUsage, usageStatus } from "./plan-usage";
import { decodeWidget } from "./widgets";
import { usageFrame } from "../testing/widget-frames";

// Local constructors, so the words hold in any zone the suite runs in.
const at = (day: number, hour: number, minute = 0) => new Date(2027, 0, day, hour, minute).getTime();
const widget = (frame: unknown) => decodeWidget(frame)!;

it("words a time by how far off it is, in the device's own zone", () => {
  const now = at(2, 10);
  expect(localWhen(at(2, 14), now)).toBe("today 14:00");
  expect(localWhen(at(3, 9, 5), now)).toBe("tomorrow 09:05");
  expect(localWhen(at(6, 14), now)).toBe("Wed 14:00");
  expect(localWhen(at(9, 14), now)).toBe("Jan 9 14:00");
  expect(localWhen(at(1, 23), now)).toBe("Jan 1 23:00");
});

it("finds the daemon's own widget by id, or by builtin and title", () => {
  expect(isPlanUsage(widget(usageFrame(Date.now())))).toBe(true);
  expect(isPlanUsage(widget({ id: "wg_x", builtin: true, definition: { title: "Claude plan usage" } }))).toBe(true);
  expect(isPlanUsage(widget({ id: "wg_x", definition: { title: "Claude plan usage" } }))).toBe(false);
});

it("reads both windows, the reset in local time, and the warning past 80", () => {
  const now = Date.now();
  const usage = planUsage(widget(usageFrame(now)), now)!;
  expect(usage.week.percent).toBe(86.8);
  expect(usage.fiveHour.percent).toBe(31.2);
  expect(usage.week.resets).toMatch(/^Resets /);
  expect(usage.warn).toBe(true);
  expect(planUsage(widget(usageFrame(now, { week: 79.9 })), now)!.warn).toBe(false);
  expect(planUsage(widget(usageFrame(now, { week: 80 })), now)!.warn).toBe(true);
});

it("puts the run-out time in local words and keeps the daemon's pace words otherwise", () => {
  const now = at(2, 10);
  const frame = usageFrame(now) as { data: Record<string, unknown> };
  frame.data.runs_out_at = new Date(at(3, 9)).toISOString();
  expect(planUsage(widget(frame), now)!.pace).toBe("At today's rate the week runs out around tomorrow 09:00");
  delete frame.data.runs_out_at;
  frame.data.pace = "Pace needs a few more readings";
  expect(planUsage(widget(frame), now)!.pace).toBe("Pace needs a few more readings");
});

it("draws no bar for a window with no reading, and nothing when neither has one", () => {
  const now = Date.now();
  const frame = usageFrame(now) as { data: Record<string, unknown> };
  frame.data.five_hour = { label: "5-hour // no reading", resets: "" };
  const usage = planUsage(widget(frame), now)!;
  expect(usage.fiveHour.percent).toBeNull();
  expect(usage.fiveHour.resets).toBe("");
  frame.data.week = {};
  expect(planUsage(widget(frame), now)).toBeNull();
  expect(planUsage(widget({ id: "wg_claude_usage", builtin: true, definition: {} }), now)).toBeNull();
});

it("keeps the last reading and says the update failed", () => {
  const now = Date.now();
  const failed = widget(usageFrame(now, { error: true }));
  expect(planUsage(failed, now)!.week.percent).toBe(86.8);
  expect(usageStatus(failed, now).words).toMatch(/^Could not update \/\/ as of /);
});
