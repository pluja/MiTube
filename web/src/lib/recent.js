/** A map that keeps only the `size` entries set last. */
export function recentMap(size) {
  const entries = new Map();
  return {
    get: (key) => entries.get(key),
    set(key, value) {
      entries.delete(key); // a Map keeps the order keys were first set in
      entries.set(key, value);
      if (entries.size > size) entries.delete(entries.keys().next().value);
    },
    delete: (key) => entries.delete(key),
    clear: () => entries.clear(),
  };
}
