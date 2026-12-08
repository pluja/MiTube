import { store } from './store.svelte.js';
import { plural, dateSpan } from './format.js';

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

export function withAge(name, date) {
  const age = ageAt(personOf(name)?.birthday, date);
  return age == null ? name : `${name} (${age})`;
}

/** "5 videos · 3 filmed": where someone appears, and what they shot. */
export function credits(person) {
  const parts = [person.videos && plural(person.videos, 'video'), person.filmed && `${person.filmed} filmed`];
  return parts.filter(Boolean).join(' · ') || plural(0, 'video');
}
