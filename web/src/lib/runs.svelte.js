// Task runs finishing, wherever an admin is: a toast says how each went.
// A finished run moves to the Tasks page's history, which the live stream
// doesn't carry, so that page fetches again when `finished.version` moves.
import { api } from './api.js';
import { live } from './live.svelte.js';
import { showToast, showError } from './toast.svelte.js';
import { finishWatcher, finishedText } from './tasks.js';

export const finished = $state({ version: 0 });

const watcher = finishWatcher();

/** For a run started here, which may be over before the stream shows it. */
export function watchRun(run) {
  watcher.watch(run.id);
  noticeRuns();
}

/** Each time the stream's runs change. */
export function noticeRuns() {
  if (!live.tasks) return;
  const gone = watcher.seen(live.tasks.runs);
  if (gone.length) tellFinished(gone);
}

async function tellFinished(ids) {
  let overview;
  try {
    overview = await api.tasks();
  } catch (e) {
    showError(e.message);
    return;
  }
  // One the stream hasn't shown yet is still unfinished: keep watching for it.
  for (const id of ids) if (overview.runs.some((r) => r.id === id)) watcher.watch(id);
  finished.version++;
  const text = finishedText(overview.history.filter((r) => ids.includes(r.id)));
  if (text) showToast(text);
}
