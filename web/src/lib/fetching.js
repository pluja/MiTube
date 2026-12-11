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
 * The first `count` items of a list again, as one list to show instead of
 * the one on screen: fetchPage(offset, limit) answers { items, total, … }
 * and is asked for `most` at a time at most. Answers the last page's fields
 * with the items, and how far into the list they reach as `fetched`. Stops
 * early once wanted() says the answer won't be shown.
 */
export async function fetchFirst(count, most, fetchPage, wanted = () => true) {
  let items = [];
  let fetched = 0;
  let page;
  do {
    page = await fetchPage(fetched, Math.min(most, count - fetched));
    items = appendUnseen(items, page.items);
    fetched += page.items.length;
  } while (fetched < count && page.items.length && fetched < page.total && wanted());
  return { ...page, items, fetched };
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

/**
 * For changes shown at once and saved meanwhile: a fetch sent before the
 * latest change, or answered while one is still being saved, has what's on
 * screen as it was before. fetching(fetch) marks such answers, merge is a
 * merge for pageData that keeps what's shown over them, and save(saving)
 * counts a change until saving() is done.
 */
export function backgroundSaves() {
  let changes = 0;
  let unsaved = 0;
  const older = new WeakSet();
  return {
    fetching: (fetch) => async () => {
      const changesBefore = changes;
      const answer = await fetch();
      if (unsaved || changes !== changesBefore) older.add(answer);
      return answer;
    },
    merge: (shown, fresh) => (older.has(fresh) ? shown : fresh),
    async save(saving) {
      changes++;
      unsaved++;
      try {
        await saving();
      } finally {
        unsaved--;
      }
    },
    isSaving: () => unsaved > 0,
  };
}
