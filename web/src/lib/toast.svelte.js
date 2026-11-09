export const toast = $state({ message: '' });
let timer;
export function showToast(message) {
  toast.message = message;
  clearTimeout(timer);
  timer = setTimeout(() => (toast.message = ''), 2500);
}
