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

  it('commits when another toast takes its place', () => {
    const { done, showToast } = windowed();
    showToast('Saved');
    assert.deepEqual(done, ['commit']);
  });

  it('only puts the page back when undone', async () => {
    const { done, runToastAction, dismissToast } = windowed();
    await runToastAction();
    dismissToast();
    assert.deepEqual(done, ['undo']);
  });
});
