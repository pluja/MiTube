import { createToaster } from './toaster.js';

export const toast = $state({ message: '', tone: 'info', action: null, shown: 0 });

const toaster = createToaster(toast);
export const { showToast, showUndo, showError, showUndoWindow, dismissToast, runToastAction } = toaster;

// What waits for its toast to go is done now rather than lost with the tab;
// the browser asks first, which gives it time to reach the server.
addEventListener('beforeunload', (e) => {
  if (!toaster.isCommitWaiting()) return;
  e.preventDefault();
  dismissToast();
});
