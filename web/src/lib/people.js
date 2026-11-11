import { store } from './store.svelte.js';
import { plural } from './format.js';

export function personOf(name, accountId) {
  const lower = name?.toLowerCase();
  return (accountId && store.people.find((p) => p.accountId === accountId))
    || store.people.find((p) => p.name.toLowerCase() === lower);
}

export const photoOf = (name, accountId) => personOf(name, accountId)?.photo;

/** Both YYYY-MM-DD. */
export function ageAt(birthday, date) {
  if (!birthday || !date || date < birthday) return null;
  const [by, bm, bd] = birthday.split('-').map(Number);
  const [y, m, d] = date.split('-').map(Number);
  return y - by - (m < bm || (m === bm && d < bd) ? 1 : 0);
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
