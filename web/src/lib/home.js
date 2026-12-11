// The home page, as /api/home answers it.

/**
 * The ids of the parts the server picked at random, as shown: sent back
 * with a refresh, they stay (less what's gone or since watched) instead of
 * being reshuffled under the viewer.
 */
export function randomlyShown(home) {
  const ids = (cards) => cards.map((card) => card.id);
  return { picks: ids(home.picks), unwatched: ids(home.unwatched.items), events: ids(home.events) };
}
