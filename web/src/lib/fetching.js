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

/**
 * load, never two at once: a call while it runs makes it run once more
 * afterwards, however many calls there were. Answers then come in the
 * order asked, and a burst of news costs two fetches. The promise settles
 * once the run the call asked for has.
 */
export function oneAtATime(load) {
  let running = null;
  let again = false;
  return function run() {
    if (running) {
      again = true;
      return running;
    }
    running = (async () => {
      try {
        do {
          again = false;
          await load();
        } while (again);
      } finally {
        running = null;
      }
    })();
    return running;
  };
}
