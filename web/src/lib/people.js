// Lookups on the people list (store.people): photos and ages.
import { store } from './store.svelte.js';

/** A person by name (case-insensitive) or, for comment authors, by linked account. */
export function personOf(name, accountId) {
  const lower = name?.toLowerCase();
  return (accountId && store.people.find((p) => p.accountId === accountId))
    || store.people.find((p) => p.name.toLowerCase() === lower);
}

export const photoOf = (name, accountId) => personOf(name, accountId)?.photo;

/** Whole years between a birthday and a date (both YYYY-MM-DD), or null. */
export function ageAt(birthday, date) {
  if (!birthday || !date || date < birthday) return null;
  const [by, bm, bd] = birthday.split('-').map(Number);
  const [y, m, d] = date.split('-').map(Number);
  return y - by - (m < bm || (m === bm && d < bd) ? 1 : 0);
}

/** "Maya (5)" when the birthday is known, as of the filming date. */
export function withAge(name, date) {
  const age = ageAt(personOf(name)?.birthday, date);
  return age == null ? name : `${name} (${age})`;
}
