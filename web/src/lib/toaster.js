// What a toast does over its life. When one goes by itself depends on the
// page (whether it's hovered, focused or behind a dialog), so ui/Toast times
// that. One toast at a time: a new one takes the old one's place, except
// that a plain one waits while one with an action shows, so news can't wipe
// out an Undo.

/**
 * toast: the state ui/Toast shows, { message, tone, action, shown }. tone is
 * info or error; action { label, run }, e.g. Undo, whose run may answer a
 * promise; shown counts toasts, so the same message twice starts afresh.
 */
export function createToaster(toast) {
  let ongone = null; // called once the toast goes, with whether its action ran
  const waiting = []; // plain messages, oldest first

  function show(message, { tone = 'info', action = null, whenGone = null } = {}) {
    if (toast.action && !action && tone === 'info') {
      waiting.push(message);
      return;
    }
    end(false);
    Object.assign(toast, { message, tone, action, shown: toast.shown + 1 });
    ongone = whenGone;
  }

  function end(actionRan) {
    if (!toast.message) return;
    const gone = ongone;
    ongone = null;
    Object.assign(toast, { message: '', tone: 'info', action: null });
    gone?.(actionRan);
  }

  function showWaiting() {
    if (!toast.message && waiting.length) show(waiting.shift());
  }

  return {
    showToast: (message, action = null) => show(message, { action }),
    showUndo: (message, undo) => show(message, { action: { label: 'Undo', run: undo } }),
    /** Stays until it's dismissed. */
    showError: (message) => show(message, { tone: 'error' }),
    /**
     * For what the server can't take back: offers Undo before it's done.
     * commit runs once that chance has passed, when the toast goes or another
     * with an action takes its place; undo only has to put the page back.
     */
    showUndoWindow(message, { undo, commit }) {
      show(message, { action: { label: 'Undo', run: undo }, whenGone: (undone) => undone || commit() });
    },
    dismissToast() {
      end(false);
      showWaiting();
    },
    /**
     * Runs the toast's action; if that fails, the error takes its place.
     * What the action shows comes before the toasts that waited.
     */
    async runToastAction() {
      const { action } = toast;
      if (!action) return;
      end(true);
      try {
        await action.run();
      } catch (e) {
        show(e.message, { tone: 'error' });
      }
      showWaiting();
    },
    /** Whether something waits for the toast to go before it's done. */
    isCommitWaiting: () => ongone !== null,
  };
}
