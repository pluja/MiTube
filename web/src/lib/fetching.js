// Fetching what the server has, as it changes underneath.

/** items, then those of page not among them: a list can reorder between pages. */
export function appendUnseen(items, page) {
  const shown = new Set(items.map((item) => item.id));
  const unseen = [];
  for (const item of page) {
    if (shown.has(item.id)) continue;
    shown.add(item.id);
    unseen.push(item);
  }
  return [...items, ...unseen];
}
