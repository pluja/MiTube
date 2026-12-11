import { showToast } from './toast.svelte.js';

/** Answers whether the text went to the clipboard; if it can't, it's shown to copy by hand. */
export async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    // Clipboard API needs HTTPS (or localhost); fall back to a prompt.
    prompt('Copy this:', text);
    return false;
  }
}

export async function copy(text, message = 'Copied') {
  if (await copyText(text)) showToast(message);
}
