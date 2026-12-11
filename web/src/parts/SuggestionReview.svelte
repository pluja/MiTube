<!--
  The Inbox's AI suggestions waiting for review, oldest first, a page at a
  time. It loads again whenever the Inbox's count of them changes.
-->
<script>
  import Button from '../ui/Button.svelte';
  import SuggestionCard from './SuggestionCard.svelte';
  import { api } from '../lib/api.js';
  import { live } from '../lib/live.svelte.js';
  import { libraryChanged } from '../lib/store.svelte.js';
  import { showToast, showError } from '../lib/toast.svelte.js';
  import { confirmDialog } from '../lib/confirm.svelte.js';
  import { plural } from '../lib/format.js';
  import { acceptedText } from '../lib/suggestions.js';

  let data = $state(null); // { suggestions, total }
  let busy = $state(false);
  let asked = $state(0); // bumped to load again when the count stays the same

  const count = $derived(live.inbox?.suggestions);
  $effect(() => {
    count;
    asked;
    let current = true;
    api.suggestions().then((r) => { if (current) data = r; }, (e) => { if (current) showError(e.message); });
    return () => (current = false);
  });

  const acceptable = $derived(data?.suggestions.filter((s) => !s.changed.length) ?? []);

  /** Answers whether it worked; what went wrong is shown, and the page loaded again. */
  async function act(action, done) {
    busy = true;
    try {
      showToast(done(await action()));
      libraryChanged();
      return true;
    } catch (e) {
      showError(e.message);
      return false;
    } finally {
      busy = false;
      asked++;
    }
  }

  const accept = (s, edits) => act(() => api.acceptSuggestion(s.id, edits), (v) => `Saved "${v.title}"`);
  const reject = (s) => act(() => api.rejectSuggestion(s.id), () => 'Rejected');
  async function acceptPage() {
    const question = { title: `Accept the AI's suggestions for ${plural(acceptable.length, 'video')}?`,
      message: 'Their titles, descriptions and tags go into the videos as the AI wrote them.', confirmLabel: 'Accept all' };
    if (!(await confirmDialog(question))) return;
    act(() => api.acceptSuggestions(acceptable.map((s) => s.id)), acceptedText);
  }
</script>

{#if data?.total}
  <section>
    <header>
      <div>
        <h2>Review AI suggestions</h2>
        <p>Titles, descriptions and tags an AI wrote for {plural(data.total, 'video')}. Accept what's right, edit what's
          nearly right and reject the rest. Nothing changes until you do.</p>
      </div>
      <Button variant="filled" disabled={busy || !acceptable.length} onclick={acceptPage}>Accept all on this page</Button>
    </header>
    <ul>
      {#each data.suggestions as s (s.id)}
        <SuggestionCard suggestion={s} {busy} onaccept={accept} onreject={reject} />
      {/each}
    </ul>
    {#if data.total > data.suggestions.length}
      <p class="muted">Showing the oldest {data.suggestions.length} of {data.total}. More show up as you go.</p>
    {/if}
  </section>
{/if}

<style>
  section { display: flex; flex-direction: column; gap: var(--sp-4); }
  header { display: flex; justify-content: space-between; align-items: flex-end; gap: var(--sp-4); }
  h2 { font-size: var(--fs-lg); }
  header p { color: var(--text-2); margin-top: var(--sp-1); max-width: 720px; }
  ul { list-style: none; margin: 0; padding: 0; }
  .muted { color: var(--text-2); font-size: var(--fs-sm); }
  @media (max-width: 655px) { header { flex-direction: column; align-items: stretch; } }
</style>
