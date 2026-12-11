// The app's own confirmation, shown by ui/ConfirmDialog, for what can't be
// undone. One question at a time.

/** request: { title, message, confirmLabel, cancelLabel, danger, answer }, or null. */
export const confirmation = $state({ request: null });

/**
 * Asks in a dialog; answers true once confirmed, false if not. danger marks
 * the confirming button as one that destroys something. A newer question
 * answers this one with false.
 */
export function confirmDialog({ title, message = '', confirmLabel = 'OK', cancelLabel = 'Cancel', danger = false }) {
  confirmation.request?.answer(false);
  return new Promise((answer) => {
    confirmation.request = { title, message, confirmLabel, cancelLabel, danger, answer };
  });
}

export function answerConfirmation(confirmed) {
  const { request } = confirmation;
  if (!request) return;
  confirmation.request = null;
  request.answer(confirmed);
}
