<script>
  import Page from '../ui/Page.svelte';
  import Button from '../ui/Button.svelte';
  import ListRow from '../ui/ListRow.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import { api } from '../lib/api.js';
  import { isAdmin } from '../lib/session.svelte.js';
  import { store, libraryChanged } from '../lib/store.svelte.js';
  import { showToast } from '../lib/toast.svelte.js';

  let loose = $state(null);
  let busy = $state('');

  $effect(() => {
    store.version;
    if (isAdmin()) api.inbox().then((r) => (loose = r.loose)).catch((e) => showToast(e.message));
  });

  const where = (path) => (path === '.' ? 'The library folder itself' : path);

  async function split(f) {
    busy = f.path;
    try {
      const r = await api.splitFolder(f.path);
      showToast(`Added ${r.videos} ${r.videos === 1 ? 'video' : 'videos'}`);
      libraryChanged();
    } catch (e) {
      showToast(e.message);
    } finally {
      busy = '';
    }
  }
</script>

{#if !isAdmin()}
  <EmptyState icon="lock" title="Only admins can see the inbox" />
{:else}
  <Page title="Inbox" width="narrow">
    {#if loose?.length === 0}
      <EmptyState icon="inbox" title="Nothing waiting">Things that need your attention show up here.</EmptyState>
    {:else if loose}
      <section>
        <h2>Folders with several videos</h2>
        <p class="hint">
          MiTube shows one video per folder. Splitting gives each video its own folder, named after the day it was
          filmed, inside the same folder, so nothing else moves. Files stay exactly as they are.
        </p>
        <ul class="rows">
          {#each loose as f (f.path)}
            <ListRow icon="folder">
              {#snippet title()}{where(f.path)}{/snippet}
              {#snippet meta()}{f.videos} videos, not shown yet{/snippet}
              <Button variant="filled" disabled={!!busy} onclick={() => split(f)}>
                {busy === f.path ? 'Splitting…' : `Split into ${f.videos} videos`}
              </Button>
            </ListRow>
          {/each}
        </ul>
      </section>
    {/if}
  </Page>
{/if}

<style>
  h2 { font-size: var(--fs-lg); }
  .hint { color: var(--text-2); margin: var(--sp-1) 0 var(--sp-4); }
</style>
