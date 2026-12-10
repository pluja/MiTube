// One stream of server-sent events while a family member is signed in, so
// open pages fetch again only when something changed instead of asking
// over and over.
import { api } from './api.js';
import { session } from './session.svelte.js';
import { libraryChanged, loadLibraryInfo } from './store.svelte.js';
import { oneAtATime } from './fetching.js';

// For admins, as the server last told them: tasks { runs, queues, paused }
// and the Inbox's counts { loose, waiting, hidden, noSubtitles, … }.
export const live = $state({ tasks: null, inbox: null });

const retryMs = 5000; // as the server's `retry:` says
const videoWatchers = new Set();

/**
 * Calls onchange whenever the video's details, files or background work
 * change. While the promise it returns is pending, news waits and then
 * comes as one call (`oneAtATime`), so its fetches answer in order. Returns
 * the stop function, so it can be an $effect's return value.
 */
export function watchVideo(id, onchange) {
  const watcher = { id, onchange: oneAtATime(onchange) };
  videoWatchers.add(watcher);
  return () => videoWatchers.delete(watcher);
}

function videoChanged(id) {
  for (const w of videoWatchers) if (w.id === id) w.onchange();
}

function catchUp() {
  libraryChanged();
  for (const w of videoWatchers) w.onchange();
}

/** Opens the stream; returns the function that closes it. */
export function connectLive() {
  let source;
  let retry;
  let closed = false;
  let broken = false; // news may have been missed while the stream was down

  function open() {
    source = new EventSource('/api/live');
    // What was fetched before the stream opened may be out of date already
    // (the first scan may have finished in between): fetch it again.
    source.onopen = () => {
      if (broken) catchUp();
      else loadLibraryInfo();
      broken = false;
    };
    source.onerror = () => {
      broken = true;
      // The browser tries again by itself after a lost connection, but not
      // after an answer that isn't the stream (signed out, a proxy's error).
      if (source.readyState === EventSource.CLOSED) retry = setTimeout(reopen, retryMs);
    };
    source.addEventListener('library', libraryChanged);
    source.addEventListener('video', (e) => videoChanged(JSON.parse(e.data).id));
    source.addEventListener('tasks', (e) => (live.tasks = JSON.parse(e.data)));
    source.addEventListener('inbox', (e) => (live.inbox = JSON.parse(e.data)));
  }

  async function reopen() {
    const me = await api.me().catch(() => null); // null: no answer, try again later
    if (closed) return;
    if (!me) retry = setTimeout(reopen, retryMs);
    else if (me.user) open();
    else session.user = null;
  }

  open();
  return () => {
    closed = true;
    clearTimeout(retry);
    source.close();
    live.tasks = live.inbox = null;
  };
}
