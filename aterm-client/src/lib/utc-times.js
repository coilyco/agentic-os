// UTC times in a seat's words, shown in the reader's own zone (COI-5514). Display only:
// the UTC words stay as real text, so a copy and a page's `textContent` still read them.
//
// No imports: a page frame runs this file's own source, and treehouse-servers
// serves a copy to published pages, so change both.

const DATE = "(?:\\d{4}-)?(?:0[1-9]|1[0-2])-(?:0[1-9]|[12]\\d|3[01])";
const TIME = "(?:[01]\\d|2[0-3]):[0-5]\\d(?::[0-5]\\d(?:\\.\\d+)?)?";
// A time or a range ending in Z, not part of a longer word, path or name.
const FORM = new RegExp(`(?<![\\w:./\\\\-])(?:(${DATE})[T ])?(${TIME})(?:Z? ?[-\u2013] ?(?:(${DATE})[T ])?(${TIME}))?Z(?!\\w|[:./\\\\-]\\w)`, "g");

const HOUR = 3_600_000;
const DAY = 24 * HOUR;
// A bare time this far from its message, on the same UTC date, crossed midnight.
const NEAR = 18 * HOUR;

function utc(year, month, day, time) {
  const [hour, minute, second = 0] = time.split(":").map(Number);
  const at = Date.UTC(year, month - 1, day, hour, minute, Math.floor(second));
  const back = new Date(at);
  return back.getUTCMonth() === month - 1 && back.getUTCDate() === day ? at : NaN;
}

function instant(date, time, anchor) {
  const from = new Date(anchor);
  const year = from.getUTCFullYear();
  if (date) {
    const parts = date.split("-").map(Number);
    if (parts.length === 3) return utc(parts[0], parts[1], parts[2], time);
    const near = [year - 1, year, year + 1].map((each) => utc(each, parts[0], parts[1], time)).filter((each) => !Number.isNaN(each));
    return near.sort((a, b) => Math.abs(a - anchor) - Math.abs(b - anchor))[0] ?? NaN;
  }
  const same = utc(year, from.getUTCMonth() + 1, from.getUTCDate(), time);
  if (same - anchor > NEAR) return same - DAY;
  if (anchor - same > NEAR) return same + DAY;
  return same;
}

const zones = new Map();

// Formatters are slow to build, so each zone builds them once. Unset is the device's.
function zoneFor(locale, timeZone) {
  const key = `${locale}|${timeZone}`;
  let zone = zones.get(key);
  if (zone) return zone;
  const format = (options) => new Intl.DateTimeFormat(locale, { timeZone, ...options });
  const clock = { hour: "2-digit", minute: "2-digit", hourCycle: "h23" };
  const numbers = new Intl.DateTimeFormat("en-US", { timeZone, year: "numeric", month: "numeric", day: "numeric" });
  zone = {
    utc: /^(?:Etc\/)?(?:UTC|GMT|UCT|Zulu)$/.test(numbers.resolvedOptions().timeZone),
    clock: format(clock),
    seconds: format({ ...clock, second: "2-digit" }),
    name: format({ timeZoneName: "short" }),
    weekday: format({ weekday: "short" }),
    date: format({ month: "short", day: "numeric" }),
    fullDate: format({ year: "numeric", month: "short", day: "numeric" }),
    parts: (at) => Object.fromEntries(numbers.formatToParts(at).map((part) => [part.type, Number(part.value)])),
  };
  zones.set(key, zone);
  return zone;
}

// One end of a time in words. `day` is empty on the message's own local day.
function words(zone, at, anchor, seconds) {
  const then = zone.parts(at);
  const now = zone.parts(anchor);
  const number = (each) => Date.UTC(each.year, each.month - 1, each.day) / DAY;
  const apart = number(then) - number(now);
  // A weekday names one day only within three either way.
  const named = Math.abs(apart) <= 3 ? zone.weekday.format(at) : (then.year === now.year ? zone.date : zone.fullDate).format(at);
  return {
    number: number(then),
    day: apart === 0 ? "" : named,
    named,
    weekday: zone.weekday.format(at),
    time: (seconds ? zone.seconds : zone.clock).format(at),
    abbr: zone.name.formatToParts(at).find((part) => part.type === "timeZoneName")?.value ?? "",
  };
}

const join = (...parts) => parts.filter(Boolean).join(" ");

function localWords(zone, start, end, anchor, seconds) {
  const from = words(zone, start, anchor, seconds);
  if (end === undefined) return join(from.day, from.time, from.abbr);
  const to = words(zone, end, anchor, seconds);
  if (from.number !== to.number) {
    // Ends on two days each say theirs, or one of them reads as the other's.
    return `${join(from.day || from.weekday, from.time, from.abbr === to.abbr ? "" : from.abbr)}-${join(to.day || to.weekday, to.time, to.abbr)}`;
  }
  if (from.abbr !== to.abbr) return `${join(from.day, from.time, from.abbr)}-${join(to.time, to.abbr)}`;
  return join(from.day, `${from.time}-${to.time}`, to.abbr);
}

/** `text` cut into plain runs and UTC times. `anchor` is when it was written, in ms. */
export function splitUtc(text, anchor, options = {}) {
  // Every form ends in digits and a Z, so most text stops here.
  if (!/\dZ/.test(text)) return [{ raw: text }];
  const zone = zoneFor(options.locale, options.timeZone);
  if (zone.utc) return [{ raw: text }];
  const out = [];
  let last = 0;
  for (const found of text.matchAll(FORM)) {
    const [raw, date, time, endDate, endTime] = found;
    // An address keeps its own characters.
    if (/\S*:\/\/\S*$/.test(text.slice(Math.max(0, found.index - 2048), found.index))) continue;
    const start = instant(date, time, anchor);
    let end;
    if (endTime) {
      end = instant(endDate || new Date(start).toISOString().slice(0, 10), endTime, anchor);
      if (!endDate && end < start) end += DAY;
    }
    if (Number.isNaN(start) || Number.isNaN(end)) continue;
    if (found.index > last) out.push({ raw: text.slice(last, found.index) });
    const seconds = time.length > 5 || (endTime?.length ?? 0) > 5;
    out.push({ raw, local: localWords(zone, start, end, anchor, seconds) });
    last = found.index + raw.length;
  }
  if (last < text.length || !out.length) out.push({ raw: text.slice(last) });
  return out;
}

export const UTC_CSS =
  ".utc{text-decoration:underline dotted;text-underline-offset:.2em}" +
  ".utc:not([data-raw])>.utc-raw{font-size:0}" +
  ".utc:not([data-raw])::after{content:attr(data-local)}";

/** A tap swaps one time between local and UTC, which a phone has no hover for. */
export function toggleUtc(event) {
  const time = event.target?.closest?.(".utc");
  // Inside a control the tap is the control's.
  if (!time || time.closest("a[href],button,label,summary,[role=button]")) return;
  const raw = time.toggleAttribute("data-raw");
  time.title = raw ? time.dataset.local : time.textContent;
}

// Where words are code, typed by the reader, or drawn where no span can go.
const SKIP = "script,style,noscript,pre,textarea,select,svg,canvas,template,title,[contenteditable]:not([contenteditable=false]),[data-utc=keep],.utc";

/** The span that shows `part.local` over `part.raw`, which stays the text. */
export function utcElement(doc, part) {
  const outer = doc.createElement("span");
  outer.className = "utc";
  outer.dataset.local = part.local;
  outer.title = part.raw;
  const inner = doc.createElement("span");
  inner.className = "utc-raw";
  inner.textContent = part.raw;
  outer.append(inner);
  return outer;
}

function convert(node, anchor, options) {
  if (!node.parentElement || node.parentElement.closest(SKIP)) return;
  const parts = splitUtc(node.data, anchor, options);
  if (!parts.some((part) => part.local)) return;
  const doc = node.ownerDocument;
  node.replaceWith(...parts.map((part) => (part.local ? utcElement(doc, part) : doc.createTextNode(part.raw))));
}

function sweep(root, anchor, options) {
  if (root.nodeType === 3) return convert(root, anchor, options);
  if (root.nodeType !== 1) return;
  const walker = root.ownerDocument.createTreeWalker(root, 4);
  const found = [];
  for (let node = walker.nextNode(); node; node = walker.nextNode()) found.push(node);
  for (const node of found) convert(node, anchor, options);
}

/** Converts a whole page, and what its own scripts write later. */
export function watchUtc(doc, anchor, options) {
  const style = doc.createElement("style");
  style.textContent = UTC_CSS;
  (doc.head || doc.documentElement).append(style);
  doc.addEventListener("click", toggleUtc);
  sweep(doc.body, anchor, options);
  new doc.defaultView.MutationObserver((records) => {
    for (const record of records) {
      if (record.type === "characterData") sweep(record.target, anchor, options);
      else for (const node of record.addedNodes) sweep(node, anchor, options);
    }
  }).observe(doc.body, { subtree: true, childList: true, characterData: true });
}
