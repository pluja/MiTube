import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { createToaster } from '../src/lib/toaster.js';

const fresh = () => {
  const toast = { message: '', tone: 'info', action: null, shown: 0 };
  return { toast, ...createToaster(toast) };
};

describe('toasts', () => {
  it('shows one at a time, the newest', () => {
    const { toast, showToast } = fresh();
    showToast('Saved');
    showToast('Saved');
    assert.equal(toast.message, 'Saved');
    assert.equal(toast.shown, 2);
  });

  it('marks an error as one', () => {
    const { toast, showError, showToast } = fresh();
    showError('The disk is full.');
    assert.deepEqual([toast.message, toast.tone], ['The disk is full.', 'error']);
    showToast('Saved');
    assert.equal(toast.tone, 'info');
  });

  it('clears when dismissed', () => {
    const { toast, showUndo, dismissToast } = fresh();
    showUndo('Hid "Beach day"', () => {});
    dismissToast();
    assert.deepEqual([toast.message, toast.action], ['', null]);
  });

  it('runs its action once, and goes', async () => {
    const { toast, showUndo, runToastAction } = fresh();
    let runs = 0;
    showUndo('Hid "Beach day"', () => runs++);
    await runToastAction();
    await runToastAction();
    assert.equal(runs, 1);
    assert.equal(toast.message, '');
  });

  it('shows why an action failed', async () => {
    const { toast, showUndo, runToastAction } = fresh();
    showUndo('Hid "Beach day"', async () => { throw new Error('No such video.'); });
    await runToastAction();
    assert.deepEqual([toast.message, toast.tone], ['No such video.', 'error']);
  });
});

describe('a toast with an action', () => {
  it('keeps its place: a plain toast waits for it to go, then shows', () => {
    const { toast, showUndo, showToast, dismissToast } = fresh();
    showUndo('Removed "Beach day"', () => {});
    showToast('Finished checking for new videos');
    assert.deepEqual([toast.message, toast.action?.label], ['Removed "Beach day"', 'Undo']);
    dismissToast();
    assert.deepEqual([toast.message, toast.action], ['Finished checking for new videos', null]);
  });

  it('lets the plain toasts that waited show in turn, oldest first', () => {
    const { toast, showUndo, showToast, dismissToast } = fresh();
    showUndo('Removed "Beach day"', () => {});
    showToast('First');
    showToast('Second');
    const seen = [];
    for (let i = 0; i < 3; i++) {
      dismissToast();
      seen.push(toast.message);
    }
    assert.deepEqual(seen, ['First', 'Second', '']);
  });

  it('shows what its action says before what waited', async () => {
    const { toast, showUndo, showToast, dismissToast, runToastAction } = fresh();
    showUndo('Removed "Beach day"', () => showToast('Put back "Beach day"'));
    showToast('Finished checking for new videos');
    await runToastAction();
    assert.equal(toast.message, 'Put back "Beach day"');
    dismissToast();
    assert.equal(toast.message, 'Finished checking for new videos');
  });

  it('shows what waited once its action is done, if it said nothing', async () => {
    const { toast, showUndo, showToast, runToastAction } = fresh();
    showUndo('Removed "Beach day"', async () => {});
    showToast('Finished checking for new videos');
    await runToastAction();
    assert.equal(toast.message, 'Finished checking for new videos');
  });

  it('gives way to a newer toast with an action, or an error', () => {
    const { toast, showUndo, showError } = fresh();
    showUndo('Removed "Beach day"', () => {});
    showUndo('Removed "Picnic"', () => {});
    assert.equal(toast.message, 'Removed "Picnic"');
    showError('The disk is full.');
    assert.deepEqual([toast.message, toast.tone], ['The disk is full.', 'error']);
  });
});

describe('an undo window', () => {
  const windowed = () => {
    const t = fresh();
    const done = [];
    t.showUndoWindow('Discarded "picnic.mp4"', { undo: () => done.push('undo'), commit: () => done.push('commit') });
    return { ...t, done };
  };

  it('commits once its toast goes', () => {
    const { done, dismissToast, isCommitWaiting } = windowed();
    assert.equal(isCommitWaiting(), true);
    dismissToast();
    dismissToast();
    assert.deepEqual(done, ['commit']);
    assert.equal(isCommitWaiting(), false);
  });

  it('commits when another toast with an action takes its place', () => {
    const { done, showUndo } = windowed();
    showUndo('Hid "Beach day"', () => {});
    assert.deepEqual(done, ['commit']);
  });

  it('stays open while a plain toast waits', () => {
    const { toast, done, showToast, dismissToast } = windowed();
    showToast('Saved');
    assert.deepEqual(done, []);
    dismissToast();
    assert.deepEqual(done, ['commit']);
    assert.equal(toast.message, 'Saved');
  });

  it('only puts the page back when undone', async () => {
    const { done, runToastAction, dismissToast } = windowed();
    await runToastAction();
    dismissToast();
    assert.deepEqual(done, ['undo']);
  });
});
