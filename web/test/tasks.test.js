import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import {
  busyQueues, estimateText, finishedText, finishWatcher, fingerprintState, groupCatalog, onlyMissingChoice, outcome, queueText,
  runProgress, runShare, runsShare, runsText, skippedByVideo, skippedText, startsAtOnce, stateText, taskRequest, undoable,
  undoQuestion, undoText,
} from '../src/lib/tasks.js';

const kind = (fields) => ({ id: 'library.web', group: 'Library', scopes: ['all', 'year', 'person', 'source'], onlyMissing: 'choice', options: [], ...fields });
const run = (fields) => ({ state: 'done', total: 40, done: 40, failedCount: 0, ...fields });

describe('the catalog', () => {
  it('keeps groups and kinds in the order the server sends them', () => {
    const catalog = [kind({ id: 'a', group: 'Library' }), kind({ id: 'b', group: 'Faces' }), kind({ id: 'c', group: 'Library' })];
    assert.deepEqual(groupCatalog(catalog).map((g) => [g.group, g.kinds.map((k) => k.id)]), [['Library', ['a', 'c']], ['Faces', ['b']]]);
  });

  it('starts a kind that is not about videos at once', () => {
    assert.equal(startsAtOnce(kind({ scopes: [] })), true);
    assert.equal(startsAtOnce(kind()), false);
  });
});

describe('taskRequest', () => {
  const form = { scope: 'year', value: '1996', onlyMissing: false, options: { language: 'es' } };

  it('names the scope, and onlyMissing only when it is a choice', () => {
    assert.deepEqual(taskRequest(kind(), form), { kind: 'library.web', scope: { type: 'year', value: '1996' }, onlyMissing: false });
    assert.deepEqual(taskRequest(kind({ onlyMissing: 'always' }), form), { kind: 'library.web', scope: { type: 'year', value: '1996' } });
  });

  it('drops the value for all videos', () => {
    assert.deepEqual(taskRequest(kind({ onlyMissing: 'never' }), { ...form, scope: 'all' }), { kind: 'library.web', scope: { type: 'all' } });
  });

  it('sends options only to kinds that take them', () => {
    const subtitles = kind({ id: 'subtitles.make', onlyMissing: 'always', options: [{ id: 'language', title: 'Language', choices: [] }] });
    assert.deepEqual(taskRequest(subtitles, { ...form, scope: 'person', value: 'Maya' }),
      { kind: 'subtitles.make', scope: { type: 'person', value: 'Maya' }, options: { language: 'es' } });
  });

  it('sends only the kind for one that starts at once', () => {
    assert.deepEqual(taskRequest(kind({ id: 'library.rescan', scopes: [] }), form), { kind: 'library.rescan' });
  });
});

describe('onlyMissingChoice', () => {
  it('speaks of videos without them by default', () => {
    assert.deepEqual(onlyMissingChoice(kind()), { label: 'Only videos without them yet', hint: 'Untick to make them again where they exist.' });
  });

  it("uses the kind's own words when it has them", () => {
    assert.deepEqual(onlyMissingChoice(kind({ onlyMissingTitle: 'Only older scans' })), { label: 'Only older scans', hint: 'Untick for all of them.' });
  });
});

describe('estimateText', () => {
  it('says how many videos and about how long', () => {
    assert.equal(estimateText({ videos: 412, seconds: 6 * 3600 }), '412 videos, about 6 hours');
    assert.equal(estimateText({ videos: 1, seconds: 30 }), '1 video, about a minute');
  });

  it('says when nothing was timed yet', () => {
    assert.equal(estimateText({ videos: 3, seconds: 0 }), '3 videos, not timed yet');
  });

  it('adds how much sound goes to a service that charges by it', () => {
    assert.equal(estimateText({ videos: 12, seconds: 600, audioSeconds: 3.5 * 3600 }), '12 videos with about 3.5 hours of sound, about 10 minutes');
  });

  it('says when no video needs it', () => {
    assert.equal(estimateText({ videos: 0, seconds: 0 }), 'No videos need this.');
  });

  it('says how many videos are skipped, and nothing when none are', () => {
    const kind = { id: 'library.check' };
    assert.equal(skippedText({ videos: 9, seconds: 0, skipped: 3 }, kind), "Skips 3 videos it can't do yet.");
    assert.equal(skippedText({ videos: 0, seconds: 0, skipped: 1 }, kind), "Skips 1 video it can't do yet.");
    assert.equal(skippedText({ videos: 9, seconds: 0 }, kind), '');
  });

  it('says which videos are skipped when the kind does', () => {
    const kind = { id: 'subtitles.redo', skipping: 'whose subtitles were fixed by hand' };
    assert.equal(skippedText({ videos: 9, seconds: 0, skipped: 2 }, kind), 'Skips 2 videos whose subtitles were fixed by hand.');
    assert.equal(skippedText({ videos: 9, seconds: 0, skipped: 1 }, kind), 'Skips 1 video whose subtitles were fixed by hand.');
  });
});

describe('runs', () => {
  it('count failed videos as finished', () => {
    assert.equal(runShare(run({ state: 'running', done: 10, failedCount: 10 })), 0.5);
    assert.equal(runShare(run({ total: 0, done: 0 })), 0);
    assert.equal(runProgress(run({ done: 38, failedCount: 2 })), '38 of 40 videos done · 2 failed');
    assert.equal(runProgress(run({ total: 1, done: 0 })), '0 of 1 video done');
  });

  it('name their state', () => {
    assert.equal(stateText(run({ state: 'queued' })), 'Waiting');
    assert.equal(stateText(run({ state: 'paused' })), 'Paused');
  });

  it('say how they went', () => {
    assert.deepEqual(outcome(run()), { tone: 'good', text: '40 videos done' });
    assert.deepEqual(outcome(run({ done: 38, failedCount: 2 })), { tone: 'warn', text: '38 videos done, 2 failed' });
    assert.deepEqual(outcome(run({ state: 'cancelled', done: 12 })), { tone: 'neutral', text: 'Cancelled after 12 of 40' });
    assert.deepEqual(outcome(run({ total: 0, done: 0 })), { tone: 'good', text: 'Done' });
    assert.deepEqual(outcome(run({ total: 0, done: 0, error: 'The disk is gone.' })), { tone: 'bad', text: 'Failed: The disk is gone.' });
  });
});

describe('undo', () => {
  it('is offered for runs of AI titles that did something', () => {
    const titles = kind({ id: 'titles.redo', group: 'Titles' });
    assert.equal(undoable(run({ kind: 'titles.redo' }), titles), true);
    assert.equal(undoable(run({ kind: 'titles.redo', state: 'cancelled', done: 3 }), titles), true);
    assert.equal(undoable(run({ kind: 'titles.redo', done: 0, failedCount: 40 }), titles), false);
    assert.equal(undoable(run({ kind: 'library.web' }), kind()), false);
    assert.equal(undoable(run({ kind: 'titles.gone' }), undefined), false);
  });

  it('asks in words that fit what the run did', () => {
    const applied = 'What it changed in 40 videos goes back to how it was before. Anything changed since is left as it is.';
    assert.deepEqual(undoQuestion(run({ title: 'Redo AI titles · applied directly', options: { mode: 'apply' } })),
      { title: 'Undo "Redo AI titles · applied directly"?', message: applied });
    assert.deepEqual(undoQuestion(run({ title: 'Redo AI titles', options: {} })), { title: 'Undo "Redo AI titles"?', message: applied });
    assert.deepEqual(undoQuestion(run({ title: 'Suggest titles · for review', options: { mode: 'review' } })), {
      title: 'Undo "Suggest titles · for review"?',
      message: 'What was accepted of its suggestions goes back to how it was before. Anything changed since is left as it is, and suggestions still waiting stay in the Inbox.',
    });
  });

  it('says what it put back and what it left', () => {
    assert.equal(undoText({ restored: 12, skipped: [] }), 'Put back 12 videos.');
    assert.equal(undoText({ restored: 0, skipped: [] }), 'Nothing left to put back.');
    const skipped = { id: 'v1', title: 'Beach day', reason: 'The title changed since.' };
    assert.equal(undoText({ restored: 1, skipped: [skipped] }), 'Put back 1 video. 1 change was left as it is.');
    assert.equal(undoText({ restored: 0, skipped: [skipped, skipped] }), 'Nothing left to put back. 2 changes were left as they are.');
  });

  it('lists each video it left once, with all its reasons', () => {
    const skipped = [
      { id: 'v1', title: 'Beach day', reason: 'The title changed since.' },
      { id: 'v1', title: 'Beach day', reason: 'The description changed since.' },
      { id: 'v2', title: '', reason: 'Video not found.' },
    ];
    assert.deepEqual(skippedByVideo(skipped), [
      { id: 'v1', title: 'Beach day', text: 'The title changed since. The description changed since.' },
      { id: 'v2', title: '', text: 'Video not found.' },
    ]);
  });
});

describe('fingerprintState', () => {
  it('follows the reading of an accepted file', () => {
    assert.deepEqual(fingerprintState({ checksum: null, status: { state: 'queued' } }),
      { text: 'Waiting to be fingerprinted again', tone: 'neutral', finished: false });
    assert.deepEqual(fingerprintState({ checksum: null, status: { state: 'working', progress: 0.456 } }),
      { text: 'Fingerprinting again (45%)', tone: 'neutral', finished: false });
    assert.equal(fingerprintState({ checksum: null, status: { state: 'working' } }).text, 'Fingerprinting again');
  });

  it('ends with the new fingerprint, or why there is none', () => {
    const taken = { sha256: 'ab12', size: 2048, taken: '2026-12-10T14:03:00Z' };
    assert.deepEqual(fingerprintState({ checksum: taken, status: { state: 'done' } }), { text: 'New fingerprint taken', tone: 'good', finished: true });
    assert.deepEqual(fingerprintState({ checksum: null, status: { state: 'failed', error: 'This file is missing.' } }),
      { text: 'This file is missing.', tone: 'bad', finished: true });
    assert.deepEqual(fingerprintState({ checksum: null, status: null }),
      { text: 'Not fingerprinted: start Fingerprint originals to take one.', tone: 'bad', finished: true });
  });
});

describe('queues', () => {
  const idle = { name: 'storyboard', working: null, waiting: 0, failed: 0, paused: false, left: 0 };

  it('show only those with something to say', () => {
    const queues = [idle, { ...idle, name: 'web copy', waiting: 2 }, { ...idle, name: 'faces', paused: true }, { ...idle, name: 'probe', failed: 1 }];
    assert.deepEqual(busyQueues(queues).map((q) => q.name), ['web copy', 'faces', 'probe']);
  });

  it('say what they are doing', () => {
    const busy = { ...idle, working: { id: 'v1', title: 'Beach day', progress: 0.456 }, waiting: 12, failed: 2, left: 1200 };
    assert.equal(queueText(busy), 'Now: Beach day (45%) · 12 waiting · 2 failed · about 20 minutes left');
    assert.equal(queueText({ ...idle, working: { id: 'v1', title: 'Beach day', progress: 0 } }), 'Now: Beach day');
    assert.equal(queueText({ ...idle, paused: true }), 'Nothing to do');
  });
});

describe('runs going on, on every page', () => {
  const going = (fields) => run({ state: 'running', done: 0, ...fields });

  it('counts them with how far along they are together', () => {
    assert.equal(runsText([going({ total: 10, done: 4 }), going({ total: 30, done: 10, failedCount: 4 })]), '2 tasks · 45%');
    assert.equal(runsShare([going({ total: 10, done: 4 }), going({ total: 0 })]), 0.4);
  });

  it('says running when none is about videos, and paused when all are', () => {
    assert.equal(runsText([going({ total: 0 })]), '1 task running');
    assert.equal(runsShare([going({ total: 0 })]), null);
    assert.equal(runsText([going({ state: 'paused' }), going({ state: 'paused' })]), '2 tasks paused');
  });

  it('says what finished', () => {
    assert.equal(finishedText([run({ title: 'Make subtitles' })]), 'Make subtitles: 40 videos done');
    assert.equal(finishedText([run(), run()]), '2 tasks finished');
    assert.equal(finishedText([]), '');
  });
});

describe('finishWatcher', () => {
  it('notices a run the stream no longer has, once', () => {
    const watcher = finishWatcher();
    assert.deepEqual(watcher.seen([{ id: 'r1' }, { id: 'r2' }]), []);
    assert.deepEqual(watcher.seen([{ id: 'r2' }]), ['r1']);
    assert.deepEqual(watcher.seen([{ id: 'r2' }]), []);
  });

  it('notices a run watched once started, even if the stream never showed it', () => {
    const watcher = finishWatcher();
    watcher.watch('r3');
    assert.deepEqual(watcher.seen([]), ['r3']);
  });
});
