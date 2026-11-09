import { showToast } from './toast.svelte.js';

export async function copy(text, message = 'Copied') {
  try {
    await navigator.clipboard.writeText(text);
    showToast(message);
  } catch {
    // Clipboard API needs HTTPS (or localhost); fall back to a prompt.
    prompt('Copy this:', text);
  }
}
