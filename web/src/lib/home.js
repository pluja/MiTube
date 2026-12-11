// The home page, as /api/home answers it.

/**
 * fresh, but with the parts the server picks at random as shown: a quiet
 * refresh shows what's new without reshuffling what's being looked at.
 */
export function keepShuffled(shown, fresh) {
  const kept = (shownPart, freshPart) => (shownPart.length ? shownPart : freshPart);
  return {
    ...fresh,
    picks: kept(shown.picks, fresh.picks),
    unwatched: { ...fresh.unwatched, items: kept(shown.unwatched.items, fresh.unwatched.items) },
    events: kept(shown.events, fresh.events),
  };
}
