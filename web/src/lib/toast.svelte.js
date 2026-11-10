/** action: { label, run } — e.g. Undo; the toast then stays a little longer. */
export const toast = $state({ message: '', action: null });
let timer;
export function showToast(message, action = null) {
  toast.message = message;
  toast.action = action;
  clearTimeout(timer);
  timer = setTimeout(() => { toast.message = ''; toast.action = null; }, action ? 6000 : 2500);
}
