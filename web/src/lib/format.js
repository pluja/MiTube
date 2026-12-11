/** 0:05, 1:02, 1:02:03 */
export function clock(sec) {
  const s = Math.round(sec);
  const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), r = s % 60;
  const mm = h ? String(m).padStart(2, '0') : m;
  return `${h ? h + ':' : ''}${mm}:${String(r).padStart(2, '0')}`;
}

/** Like clock, but empty for an unknown length. */
export const duration = (sec) => (sec ? clock(sec) : '');

/** "2 minutes", "1.5 hours": how long something will take, roughly. */
export function roughly(sec) {
  if (sec < 90) return 'a minute';
  if (sec < 3600) return `${Math.round(sec / 60)} minutes`;
  const hours = Math.round(sec / 1800) / 2;
  return hours === 1 ? 'an hour' : `${hours} hours`;
}

const rtf = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });
const units = [['year', 365], ['month', 30], ['week', 7], ['day', 1]];

// A video's date is a day (2009-08-02), a month (1997-12), a year (1990), or
// from one to another of these (1985/1992), as in internal/library/dates.go.
export const datePattern = String.raw`\d{4}(-\d{2}){0,2}('?s)?(\s*[\-–\/]\s*\d{4}(-\d{2}){0,2})?`;
const dayOrMoment = /^\d{4}-\d{2}-\d{2}(T|$)/;
const asDate = (point) => new Date(`${point.padEnd(10, '-01')}T12:00:00`);

/** The first and last day a date can mean, as YYYY-MM-DD. */
export function dateSpan(date) {
  const [from, to = from] = date.split('/');
  const [y, m] = to.split('-').map(Number);
  const last = to.length === 4 ? `${to}-12-31` : to.length === 7 ? `${to}-${new Date(y, m, 0).getDate()}` : to;
  return [from.padEnd(10, '-01'), last];
}

// Calendar days, not elapsed hours: "2026-11-09" is "today" all day, in the
// viewer's own timezone. A vague date is as long ago as its middle, or a
// span of years.
export function ago(date) {
  if (!dayOrMoment.test(date)) {
    const [first, last] = dateSpan(date).map(asDate);
    const years = [last, first].map((d) => new Date().getFullYear() - d.getFullYear());
    return years[0] === years[1] ? ago(isoDate(new Date((+first + +last) / 2))) : `${years[0]}–${years[1]} years ago`;
  }
  const d = new Date(date.length === 10 ? date + 'T00:00' : date);
  const today = new Date();
  today.setHours(0, 0, 0, 0);
  const days = Math.round((d - today) / 864e5);
  for (const [unit, n] of units) {
    if (Math.abs(days) >= n || unit === 'day') return rtf.format(Math.round(days / n), unit);
  }
}

const formats = {
  4: new Intl.DateTimeFormat(undefined, { year: 'numeric' }),
  7: new Intl.DateTimeFormat(undefined, { month: 'short', year: 'numeric' }),
  10: new Intl.DateTimeFormat(undefined, { day: 'numeric', month: 'short', year: 'numeric' }),
};

/** "14 Jul 2009", "Dec 1997", "1990", "1985–1992". */
export function fullDate(date) {
  const [from, to] = date.split('/');
  if (!to) return formats[from.length]?.format(asDate(from)) ?? date;
  if (from.length === to.length) return formats[from.length].formatRange(asDate(from), asDate(to));
  return `${fullDate(from)} – ${fullDate(to)}`;
}

export function bytes(n) {
  const u = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return `${n.toFixed(i ? 1 : 0)} ${u[i]}`;
}

export function people(v) {
  const names = v.people ?? [];
  if (!names.length) return 'Family';
  if (names.length <= 3) return names.join(', ');
  return `${names.slice(0, 2).join(', ')} and ${names.length - 2} more`;
}

export function hue(str = '') {
  let h = 0;
  for (const c of str) h = (h * 31 + c.codePointAt(0)) >>> 0;
  return h % 360;
}

const steps = [['year', 31536e6], ['month', 2592e6], ['week', 6048e5], ['day', 864e5], ['hour', 36e5], ['minute', 6e4]];
export function relTime(iso) {
  const ms = new Date(iso) - new Date();
  for (const [unit, n] of steps) {
    if (Math.abs(ms) >= n) return rtf.format(Math.round(ms / n), unit);
  }
  return 'just now';
}

export const plural = (n, word, many = word + 's') => `${n} ${n === 1 ? word : many}`;

export const views = (n) => (n ? plural(n, 'view') : 'No views yet');

/** YYYY-MM-DD in the viewer's own timezone, unlike toISOString (UTC). */
export function isoDate(d = new Date()) {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

/** Days from today to a YYYY-MM-DD day; 29 February rolls over to 1 March. */
export function daysUntil(date) {
  const [y, m, d] = date.split('-').map(Number);
  const today = new Date();
  today.setHours(0, 0, 0, 0);
  return Math.round((new Date(y, m - 1, d) - today) / 864e5);
}

/** "today", "tomorrow", "on Friday", "on 3 January". */
export function untilDay(date) {
  const days = daysUntil(date);
  if (days === 0) return 'today';
  if (days === 1) return 'tomorrow';
  const [y, m, d] = date.split('-').map(Number);
  return 'on ' + new Date(y, m - 1, d).toLocaleDateString(undefined, days < 7 ? { weekday: 'long' } : { day: 'numeric', month: 'long' });
}

// 1:05 or 1:02:03
const stamp = /\b(?:(\d{1,2}):)?([0-5]?\d):([0-5]\d)\b/g;
const seconds = (m) => (+(m[1] ?? 0)) * 3600 + +m[2] * 60 + +m[3];

/** Splits text into plain parts and { text, t } timestamp parts. */
export function timeParts(text) {
  const out = [];
  let last = 0;
  for (const m of text.matchAll(stamp)) {
    out.push({ text: text.slice(last, m.index) });
    out.push({ text: m[0], t: seconds(m) });
    last = m.index + m[0].length;
  }
  out.push({ text: text.slice(last) });
  return out;
}

/**
 * Chapters from description lines like "0:00 Arrival", the YouTube way:
 * at least two, the first at 0:00, in order. Otherwise none.
 */
export function chapters(description = '') {
  const list = [];
  for (const line of description.split('\n')) {
    const m = /^\s*((?:\d{1,2}:)?[0-5]?\d:[0-5]\d)\s+[-–—:]?\s*(.+)$/.exec(line);
    if (!m) continue;
    const t = seconds([...m[1].matchAll(stamp)][0]);
    if (list.length && t <= list.at(-1).t) return [];
    list.push({ t, title: m[2].trim() });
  }
  return list.length >= 2 && list[0].t === 0 ? list : [];
}

/**
 * The moment a search result shows what was searched for (by its pictures) or
 * says it (in its subtitles): { at, text: "Seen at 1:23" }, or null for neither.
 */
export function foundAt(video) {
  if (video.seenAt != null) return { at: video.seenAt, text: `Seen at ${clock(video.seenAt)}` };
  if (video.saidAt != null) return { at: video.saidAt, text: `Said at ${clock(video.saidAt)}` };
  return null;
}

export function likedBy(names) {
  if (!names.length) return 'Be the first to like this';
  if (names.length <= 3) return 'Liked by ' + names.join(', ');
  return `Liked by ${names.slice(0, 2).join(', ')} and ${names.length - 2} others`;
}

export function languageName(code) {
  try { return new Intl.DisplayNames(['en'], { type: 'language' }).of(code) ?? code; } catch { return code; }
}
