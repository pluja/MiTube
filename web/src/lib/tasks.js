// The Tasks page's wording and the requests it makes, from what
// GET /api/admin/tasks answers.
import { plural, roughly } from './format.js';

/** The catalog as [{ group, kinds }], in the server's order. */
export function groupCatalog(catalog) {
  const groups = new Map();
  for (const kind of catalog) groups.set(kind.group, [...(groups.get(kind.group) ?? []), kind]);
  return [...groups].map(([group, kinds]) => ({ group, kinds }));
}

/** A kind with no scopes isn't about videos (looking for new files): it starts at once. */
export const startsAtOnce = (kind) => kind.scopes.length === 0;

/**
 * The body of an estimate or a start. form: { scope, value, onlyMissing,
 * options }, where value is the year, person or source the scope names.
 */
export function taskRequest(kind, { scope, value, onlyMissing, options }) {
  if (startsAtOnce(kind)) return { kind: kind.id };
  const request = { kind: kind.id, scope: scope === 'all' ? { type: 'all' } : { type: scope, value } };
  if (kind.onlyMissing === 'choice') request.onlyMissing = onlyMissing;
  if (kind.options.length) request.options = { ...options };
  return request;
}

/** The label and hint of a kind's "only missing" choice, in its own words when it has them. */
export function onlyMissingChoice(kind) {
  if (kind.onlyMissingTitle) return { label: kind.onlyMissingTitle, hint: 'Untick for all of them.' };
  return { label: 'Only videos without them yet', hint: 'Untick to make them again where they exist.' };
}

/** "412 videos, about 6 hours"; subtitles add how much sound there is. */
export function estimateText({ videos, seconds, audioSeconds }) {
  if (!videos) return 'No videos need this.';
  const sound = audioSeconds ? ` with about ${roughly(audioSeconds)} of sound` : '';
  return `${plural(videos, 'video')}${sound}, ${seconds ? `about ${roughly(seconds)}` : 'not timed yet'}`;
}

/**
 * "Skips 3 videos whose subtitles were fixed by hand.", as the kind says which, or
 * "Skips 3 videos it can't do yet." and its description says why; nothing when none are.
 */
export const skippedText = ({ skipped }, kind) => (skipped ? `Skips ${plural(skipped, 'video')} ${kind.skipping || "it can't do yet"}.` : '');

const states = { queued: 'Waiting', running: 'Running', paused: 'Paused', cancelled: 'Cancelled', done: 'Done' };

/** A run's state, for people. */
export const stateText = (run) => states[run.state] ?? run.state;

/** How far along a run is, 0..1: videos done or failed. */
export const runShare = (run) => (run.total ? (run.done + run.failedCount) / run.total : 0);

/** "38 of 40 done · 2 failed". */
export function runProgress(run) {
  const failed = run.failedCount ? ` · ${run.failedCount} failed` : '';
  return `${run.done} of ${plural(run.total, 'video')} done${failed}`;
}

/** How a finished run went, and the badge tone that says so. */
export function outcome(run) {
  const failed = run.failedCount ? `, ${run.failedCount} failed` : '';
  if (run.state === 'cancelled') return { tone: 'neutral', text: `Cancelled after ${run.done} of ${run.total}${failed}` };
  if (run.error) return { tone: 'bad', text: `Failed: ${run.error}` };
  if (!run.total) return { tone: 'good', text: 'Done' };
  return { tone: run.failedCount ? 'warn' : 'good', text: `${plural(run.done, 'video')} done${failed}` };
}

/** What finished, for a toast: one run and how it went, or how many; '' for none. */
export function finishedText(runs) {
  if (runs.length === 1) return `${runs[0].title}: ${outcome(runs[0]).text}`;
  return runs.length ? `${runs.length} tasks finished` : '';
}

/** "2 tasks · 45%", for the runs going on, shown on every page; the share counts what's done of the runs about videos. */
export function runsText(runs) {
  const tasks = plural(runs.length, 'task');
  if (runs.every((r) => r.state === 'paused')) return `${tasks} paused`;
  const share = runsShare(runs);
  return share === null ? `${tasks} running` : `${tasks} · ${Math.floor(share * 100)}%`;
}

/** How far along the runs about videos are together, 0..1; null if none is. */
export function runsShare(runs) {
  const counted = runs.filter((r) => r.total > 0);
  if (!counted.length) return null;
  const total = counted.reduce((n, r) => n + r.total, 0);
  return counted.reduce((n, r) => n + r.done + r.failedCount, 0) / total;
}

/**
 * Notices runs finishing: those seen unfinished, or watched once started,
 * that the stream no longer has. A quick run may be over before the stream
 * ever shows it, hence watch.
 */
export function finishWatcher() {
  const unfinished = new Set();
  return {
    watch: (id) => unfinished.add(id),
    /** runs: the stream's, as they are now; answers the ids gone since. */
    seen(runs) {
      const running = new Set(runs.map((r) => r.id));
      for (const id of running) unfinished.add(id);
      const gone = [...unfinished].filter((id) => !running.has(id));
      for (const id of gone) unfinished.delete(id);
      return gone;
    },
  };
}

/** Queues worth showing: busy, holding failures, or paused. */
export const busyQueues = (queues) => queues.filter((q) => q.working || q.waiting || q.failed || q.paused);

/** "Now: Beach day (45%) · 12 waiting · 2 failed · about 20 minutes left". */
export function queueText(queue) {
  const parts = [];
  if (queue.working) {
    const percent = queue.working.progress ? ` (${Math.floor(queue.working.progress * 100)}%)` : '';
    parts.push(`Now: ${queue.working.title}${percent}`);
  }
  if (queue.waiting) parts.push(`${queue.waiting} waiting`);
  if (queue.failed) parts.push(`${queue.failed} failed`);
  if (queue.left) parts.push(`about ${roughly(queue.left)} left`);
  return parts.join(' · ') || 'Nothing to do';
}

/** Runs of AI titles change videos' details, which an undo puts back. kind: the run's, from the catalog. */
export const undoable = (run, kind) => kind?.group === 'Titles' && run.done > 0;

/** { title, message }: what undoing a run of AI titles does; a run from before the choice of mode applied its suggestions. */
export function undoQuestion(run) {
  const message = run.options.mode === 'review'
    ? 'What was accepted of its suggestions goes back to how it was before. Anything changed since is left as it is, and suggestions still waiting stay in the Inbox.'
    : `What it changed in ${plural(run.done, 'video')} goes back to how it was before. Anything changed since is left as it is.`;
  return { title: `Undo "${run.title}"?`, message };
}

/** What an undo did, from its answer { restored, skipped }. */
export function undoText({ restored, skipped }) {
  const back = restored ? `Put back ${plural(restored, 'video')}.` : 'Nothing left to put back.';
  if (!skipped.length) return back;
  const one = skipped.length === 1;
  return `${back} ${plural(skipped.length, 'change')} ${one ? 'was' : 'were'} left as ${one ? 'it is' : 'they are'}.`;
}

/** An undo's skipped changes as videos, each once: [{ id, title, text }], text being its reasons. */
export function skippedByVideo(skipped) {
  const byId = new Map();
  for (const s of skipped) {
    const video = byId.get(s.id);
    if (video) video.text += ` ${s.reason}`;
    else byId.set(s.id, { id: s.id, title: s.title, text: s.reason });
  }
  return [...byId.values()];
}

/**
 * How taking a new fingerprint goes after a file was accepted, from
 * { checksum, status } as GET …/checksum answers: { text, tone, finished }.
 */
export function fingerprintState({ checksum, status }) {
  if (status?.state === 'failed') return { text: status.error, tone: 'bad', finished: true };
  if (checksum) return { text: 'New fingerprint taken', tone: 'good', finished: true };
  if (status?.state === 'queued') return { text: 'Waiting to be fingerprinted again', tone: 'neutral', finished: false };
  if (status?.state === 'working') {
    const percent = status.progress ? ` (${Math.floor(status.progress * 100)}%)` : '';
    return { text: `Fingerprinting again${percent}`, tone: 'neutral', finished: false };
  }
  // The reading was lost, as after a restart.
  return { text: 'Not fingerprinted: start Fingerprint originals to take one.', tone: 'bad', finished: true };
}
