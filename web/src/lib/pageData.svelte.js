import { untrack } from 'svelte';
import { keep, recall } from './pageMemory.js';
import { store } from './store.svelte.js';
import { showToast } from './toast.svelte.js';

/**
 * What a page shows from the server: fetched when it opens, and again
 * whenever the library changes, quietly: what's on screen stays until the
 * new answer replaces it with merge(shown, fresh). Back and Forward start
 * from what was shown, kept under `name`. Call it while a component starts.
 *
 * Answers { data, error, retry }: data is null until the first answer;
 * error is set when that fails. A later failure is a toast, as the page
 * still shows what it had.
 */
export function pageData(name, fetch, merge = (shown, fresh) => fresh) {
  const page = $state({ data: recall(name) ?? null, error: null, retry });
  let asked = 0;

  async function load() {
    const id = ++asked;
    try {
      const fresh = await fetch();
      if (id !== asked) return;
      page.data = page.data ? merge(page.data, fresh) : fresh;
      page.error = null;
    } catch (e) {
      if (id !== asked) return;
      if (page.data) refreshFailed(e);
      else page.error = e;
    }
  }

  function retry() {
    page.error = null;
    load();
  }

  keep(name, () => $state.snapshot(page.data));
  $effect(() => {
    store.version;
    untrack(load);
  });
  return page;
}

export function refreshFailed(error) {
  showToast(`Couldn't update this page: ${error.message}`);
}
