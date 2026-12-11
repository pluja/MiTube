<!--
  The Inbox's possible duplicates: the same file in more than one place,
  each copy with where it is and a way to drop it. Nothing is deleted.
  onpreview(video): plays a source video waiting in the Inbox.
-->
<script>
  import { untrack } from 'svelte';
  import ListRow from '../ui/ListRow.svelte';
  import Button from '../ui/Button.svelte';
  import Badge from '../ui/Badge.svelte';
  import Thumbnail from '../ui/Thumbnail.svelte';
  import { api } from '../lib/api.js';
  import { live } from '../lib/live.svelte.js';
  import { store, libraryChanged } from '../lib/store.svelte.js';
  import { editUrl } from '../lib/router.svelte.js';
  import { showToast, showError } from '../lib/toast.svelte.js';
  import { bytes } from '../lib/format.js';

  let { onpreview } = $props();

  let groups = $state([]);
  let total = $state(0);
  let busy = $state(false);

  // The page from offset; null if it failed, or a later ask overtook it.
  let asked = 0;
  async function fetchPage(offset) {
    const mine = ++asked;
    try {
      const page = await api.duplicates({ offset });
      return mine === asked ? page : null;
    } catch (e) {
      if (mine === asked) showError(e.message);
      return null;
    }
  }
  async function load() {
    const page = await fetchPage(0);
    if (page) [groups, total] = [page.groups, page.total];
  }
  async function showMore() {
    const page = await fetchPage(groups.length);
    if (page) [groups, total] = [[...groups, ...page.groups], page.total];
  }
  // A group can lose a copy without the count of groups changing: the
  // library changing says so.
  $effect(() => { live.inbox; store.version; untrack(load); });

  async function act(call, done) {
    busy = true;
    try {
      await call();
      showToast(done);
      libraryChanged();
    } catch (e) {
      showError(e.message);
    }
    busy = false;
  }

  const hideWaiting = (v) => act(() => api.decide({ ids: [v.id], decision: 'hidden' }), `Hid "${v.title}"`);

  function trash(v) {
    const question = v.source
      ? `Hide "${v.title}" (${v.path})?\n\nThe file stays in ${v.source}. You can put it back from the Inbox.`
      : `Move "${v.title}" (${v.path}) to the trash?\n\nThe folder is moved to library/.trash/. Nothing is deleted, and you can move it back by hand.`;
    if (!confirm(question)) return;
    act(() => api.trashVideo(v.id), v.source ? `Hid "${v.title}"` : `Moved "${v.title}" to the trash`);
  }
</script>

{#if total}
  <section>
    <header>
      <h2>Possible duplicates</h2>
      <p>The same file, in more than one place. Keep the copy you want and move the others to the trash, or hide a source's
        copy. Nothing is deleted.</p>
    </header>
    {#each groups as group (group.sha256)}
      <div>
        <h3>In {group.videos.length} places · {bytes(group.videos[0].size)}</h3>
        <ul class="rows">
          {#each group.videos as v (v.id)}
            <ListRow>
              {#snippet lead()}<span class="thumb"><Thumbnail video={v} radius="var(--r-sm)" /></span>{/snippet}
              {#snippet title()}
                {#if v.waiting}
                  <button type="button" class="link" onclick={() => onpreview(v)}>{v.title}</button>
                {:else}
                  <a href={editUrl(v.id)}>{v.title}</a>
                {/if}
              {/snippet}
              {#snippet meta()}<span class="path">{v.path}</span>{/snippet}
              {#if v.waiting}
                <Badge tone="warn">Waiting in the Inbox</Badge>
                <Button size="sm" disabled={busy} onclick={() => hideWaiting(v)}>Hide</Button>
              {:else}
                <Button size="sm" disabled={busy} onclick={() => trash(v)}>{v.source ? 'Hide' : 'Move to trash'}</Button>
              {/if}
            </ListRow>
          {/each}
        </ul>
      </div>
    {/each}
    {#if groups.length < total}<Button variant="ghost" onclick={showMore}>Show more</Button>{/if}
  </section>
{/if}

<style>
  section { display: flex; flex-direction: column; gap: var(--sp-4); }
  h2 { font-size: var(--fs-lg); }
  header p { color: var(--text-2); margin-top: var(--sp-1); max-width: 720px; }
  h3 { font-size: var(--fs-sm); color: var(--text-2); }
  .thumb { width: 96px; flex: none; }
  .link { padding: 0; border: 0; background: none; cursor: pointer; text-align: left; font-weight: inherit; }
  .link:hover { text-decoration: underline; }
  .path { overflow-wrap: anywhere; }
</style>
