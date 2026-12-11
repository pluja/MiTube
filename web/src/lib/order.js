// Changing the order of a list without changing the list itself.

/** list with the item at from moved to index to (kept within the list). */
export function moveTo(list, from, to) {
  const moved = [...list];
  const [item] = moved.splice(from, 1);
  moved.splice(Math.max(0, Math.min(to, moved.length)), 0, item);
  return moved;
}

/** list with item put back at index at, or last if the list got shorter. */
export const insertAt = (list, item, at) => [...list.slice(0, at), item, ...list.slice(at)];
