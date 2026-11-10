export function duration(sec) {
  if (!sec) return '';
  const s = Math.round(sec);
  const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), r = s % 60;
  const mm = h ? String(m).padStart(2, '0') : m;
  return `${h ? h + ':' : ''}${mm}:${String(r).padStart(2, '0')}`;
}

const rtf = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });
const units = [['year', 365], ['month', 30], ['week', 7], ['day', 1]];

// Calendar-day distance for filming dates ("2026-11-09" is "today" all day,
// in the viewer's own timezone).
export function ago(date) {
  const d = new Date(date.length === 10 ? date + 'T00:00' : date);
  const today = new Date();
  today.setHours(0, 0, 0, 0);
  const days = Math.round((d - today) / 864e5);
  for (const [unit, n] of units) {
    if (Math.abs(days) >= n || unit === 'day') return rtf.format(Math.round(days / n), unit);
  }
}

const full = new Intl.DateTimeFormat(undefined, { day: 'numeric', month: 'short', year: 'numeric' });
export const fullDate = (date) => full.format(new Date(date + 'T12:00:00'));

export function bytes(n) {
  const u = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return `${n.toFixed(i ? 1 : 0)} ${u[i]}`;
}

export const people = (v) => (v.people?.length ? v.people.join(', ') : 'Family');

// Stable color per name/id, so the same person always gets the same avatar.
export function hue(str = '') {
  let h = 0;
  for (const c of str) h = (h * 31 + c.codePointAt(0)) >>> 0;
  return h % 360;
}

// Fine-grained relative time for timestamps ("5 minutes ago", "in 6 days").
const steps = [['year', 31536e6], ['month', 2592e6], ['week', 6048e5], ['day', 864e5], ['hour', 36e5], ['minute', 6e4]];
export function relTime(iso) {
  const ms = new Date(iso) - new Date();
  for (const [unit, n] of steps) {
    if (Math.abs(ms) >= n) return rtf.format(Math.round(ms / n), unit);
  }
  return 'just now';
}

export const views = (n) => (n ? `${n} ${n === 1 ? 'view' : 'views'}` : 'No views yet');

/** YYYY-MM-DD in the viewer's own timezone. */
export function isoDate(d = new Date()) {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

// Timestamps like 1:05 or 1:02:03, as in YouTube comments and descriptions.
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

export function likedBy(names) {
  if (!names.length) return 'Be the first to like this';
  if (names.length <= 3) return 'Liked by ' + names.join(', ');
  return `Liked by ${names.slice(0, 2).join(', ')} and ${names.length - 2} others`;
}

/** A language code's name in English: "es" → "Spanish". */
export function languageName(code) {
  try { return new Intl.DisplayNames(['en'], { type: 'language' }).of(code) ?? code; } catch { return code; }
}
