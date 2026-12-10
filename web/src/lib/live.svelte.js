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

// Browsers open at most six connections to a server over plain HTTP/1.1,
// and a stream holds one for as long as it's open: with a few tabs open,
// every other request would wait. A tab hidden for a while lets its stream
// go, and catches up as after a lost connection when it's shown again.
const hiddenMs = 30_000;

/** Opens the stream while the page is shown; returns the function that closes it. */
export function connectLive() {
  let source = null; // null while the page is hidden
  let retry;
  let letGoLater;
  let closed = false;
  let broken = false; // news may have been missed while the stream was down

  function open() {
    const stream = new EventSource('/api/live');
    source = stream;
    // What was fetched before the stream opened may be out of date already
    // (the first scan may have finished in between): fetch it again.
    stream.onopen = () => {
      if (broken) catchUp();
      else loadLibraryInfo();
      broken = false;
    };
    stream.onerror = () => {
      broken = true;
      // The browser tries again by itself after a lost connection, but not
      // after an answer that isn't the stream (signed out, a proxy's error).
      if (stream.readyState === EventSource.CLOSED) retry = setTimeout(() => reopen(stream), retryMs);
    };
    stream.addEventListener('library', libraryChanged);
    stream.addEventListener('video', (e) => videoChanged(JSON.parse(e.data).id));
    stream.addEventListener('tasks', (e) => { live.tasks = JSON.parse(e.data); });
    stream.addEventListener('inbox', (e) => { live.inbox = JSON.parse(e.data); });
  }

  async function reopen(failed) {
    const me = await api.me().catch(() => null); // null: no answer, try again later
    if (closed || source !== failed) return; // let go or opened again meanwhile
    if (!me) retry = setTimeout(() => reopen(failed), retryMs);
    else if (me.user) open();
    else session.user = null;
  }

  function letGo() {
    clearTimeout(retry);
    source?.close();
    source = null;
    broken = true;
  }

  function onVisibilityChange() {
    clearTimeout(letGoLater);
    if (document.visibilityState === 'hidden') letGoLater = setTimeout(letGo, hiddenMs);
    else if (!source) open();
  }

  document.addEventListener('visibilitychange', onVisibilityChange);
  if (document.visibilityState === 'hidden') broken = true; // opened in the background: it opens once shown
  else open();
  return () => {
    closed = true;
    clearTimeout(retry);
    clearTimeout(letGoLater);
    document.removeEventListener('visibilitychange', onVisibilityChange);
    source?.close();
    live.tasks = live.inbox = null;
  };
}
