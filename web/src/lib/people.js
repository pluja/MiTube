import { store } from './store.svelte.js';
import { plural, dateSpan, isoDate } from './format.js';

export function personOf(name, accountId) {
  const lower = name?.toLowerCase();
  return (accountId && store.people.find((p) => p.accountId === accountId))
    || store.people.find((p) => p.name.toLowerCase() === lower);
}

export const photoOf = (name, accountId) => personOf(name, accountId)?.photo;

/** Both YYYY-MM-DD. */
function ageOn(birthday, day) {
  if (day < birthday) return null;
  const [by, bm, bd] = birthday.split('-').map(Number);
  const [y, m, d] = day.split('-').map(Number);
  return y - by - (m < bm || (m === bm && d < bd) ? 1 : 0);
}

/** An age, or "4–5" when the date is vague enough to span a birthday. */
export function ageAt(birthday, date) {
  if (!birthday || !date) return null;
  const [first, last] = dateSpan(date);
  const youngest = ageOn(birthday, first) ?? 0, oldest = ageOn(birthday, last);
  return oldest == null || youngest === oldest ? oldest : `${youngest}–${oldest}`;
}

/** Someone's next birthday, today or later: { on: YYYY-MM-DD, turns }, or null. 29 February is 1 March in other years. */
export function nextBirthday(birthday, today = isoDate()) {
  if (!birthday || birthday > today) return null;
  const [born, month, day] = birthday.split('-').map(Number);
  const year = Number(today.slice(0, 4));
  const inYear = (y) => isoDate(new Date(y, month - 1, day));
  const on = inYear(year) >= today ? inYear(year) : inYear(year + 1);
  return { on, turns: Number(on.slice(0, 4)) - born };
}

/**
 * The video's people, most on screen first, then those tagged but never
 * seen, as tagged. cast: [{ name, spans: [{ from, to }] }].
 */
export function byScreenTime(video, cast = []) {
  const seen = new Map(cast.map((c) => [c.name.toLowerCase(), c]));
  const names = [...cast.map((c) => c.name), ...(video.people ?? [])];
  const unique = names.filter((name, i) => names.findIndex((n) => n.toLowerCase() === name.toLowerCase()) === i);
  return unique
    .map((name) => {
      const spans = seen.get(name.toLowerCase())?.spans ?? [];
      return { name, spans, seconds: spans.reduce((sum, s) => sum + s.to - s.from, 0) };
    })
    .sort((a, b) => b.seconds - a.seconds);
}

/** Whom name can be merged into, as options for a Select: everyone else, with the videos they're in or filmed. */
export function mergeTargets(people, name) {
  const lower = name.toLowerCase();
  return people
    .filter((p) => p.name.toLowerCase() !== lower)
    .map((p) => ({ value: p.name, label: p.name, count: p.videos + p.filmed }));
}

/** "5 videos · 3 filmed": where someone appears, and what they shot. */
export function credits(person) {
  const parts = [person.videos && plural(person.videos, 'video'), person.filmed && `${person.filmed} filmed`];
  return parts.filter(Boolean).join(' · ') || plural(0, 'video');
}
