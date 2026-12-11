<!--
  The Inbox's possible duplicates: the same file in more than one place,
  each copy with where it is and a way to drop it. Nothing is deleted.
  A copy's thumbnail plays it here, to compare the copies before dropping one.
  onpreview(video): plays a source video waiting in the Inbox.
-->
<script>
  import { untrack } from 'svelte';
  import { SvelteSet } from 'svelte/reactivity';
  import ListRow from '../ui/ListRow.svelte';
  import Button from '../ui/Button.svelte';
  import Badge from '../ui/Badge.svelte';
  import Thumbnail from '../ui/Thumbnail.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import { api, videoSrc } from '../lib/api.js';
  import { live } from '../lib/live.svelte.js';
  import { store, libraryChanged } from '../lib/store.svelte.js';
  import { editUrl } from '../lib/router.svelte.js';
  import { showToast, showUndo, showError } from '../lib/toast.svelte.js';
  import { confirmDialog } from '../lib/confirm.svelte.js';
  import { bytes } from '../lib/format.js';

  let { onpreview } = $props();

  const pageSize = 60;
  const mostAtOnce = 1000; // the most the server sends at once
  let groups = $state([]);
  let total = $state(0);
  const working = new SvelteSet(); // ids of copies being dealt with: only theirs wait
  let watching = $state(null); // the copy playing in the dialog

  // One waiting in the Inbox plays in the Inbox's own preview, which decides about it.
  function watch(v) {
    if (v.waiting) onpreview(v);
    else watching = v;
  }

  // The page from offset; null if it failed, or a later ask or a change made here overtook it.
  let asked = 0;
  async function fetchPage(offset, limit) {
    const mine = ++asked;
    try {
      const page = await api.duplicates({ offset, limit });
      return mine === asked ? page : null;
    } catch (e) {
      if (mine === asked) showError(e.message);
      return null;
    }
  }
  // As many as are shown, so the list stays where it is while you work down it.
  async function refresh() {
    const page = await fetchPage(0, Math.min(Math.max(pageSize, groups.length), mostAtOnce));
    if (page) [groups, total] = [page.groups, page.total];
  }
  async function showMore() {
    const page = await fetchPage(groups.length, pageSize);
    if (page) [groups, total] = [[...groups, ...page.groups], page.total];
  }
  // A group can lose a copy without the count of groups changing: the
  // library changing says so.
  $effect(() => { live.inbox; store.version; untrack(refresh); });

  function changed() {
    asked++;
    libraryChanged();
  }

  // Takes the copy off its group at once; a group left with one isn't a duplicate any more.
  function takeOut(v) {
    const left = groups.map((g) => ({ ...g, videos: g.videos.filter((x) => x.id !== v.id) })).filter((g) => g.videos.length > 1);
    total -= groups.length - left.length;
    groups = left;
  }

  async function act(v, call) {
    working.add(v.id);
    try {
      await call();
    } finally {
      working.delete(v.id);
    }
    takeOut(v);
    changed();
  }

  // A source's file stays where it is, so hiding its copy can be undone.
  async function hide(v) {
    const before = v.decision ?? '';
    try {
      await act(v, () => (v.waiting ? api.decide({ ids: [v.id], decision: 'hidden' }) : api.trashVideo(v.id)));
    } catch (e) {
      showError(e.message);
      return false;
    }
    showUndo(`Hid "${v.title}"`, async () => {
      await api.decide({ ids: [v.id], decision: before });
      changed();
      showToast(`Put back "${v.title}"`);
    });
    return true;
  }

  async function trash(v) {
    const question = { title: `Move "${v.title}" to the trash?`, confirmLabel: 'Move to trash', danger: true,
      message: `${v.path} is moved to library/.trash/. Nothing is deleted, and you can move it back by hand.` };
    if (!(await confirmDialog(question))) return false;
    try {
      await act(v, () => api.trashVideo(v.id));
      showToast(`Moved "${v.title}" to the trash`);
      return true;
    } catch (e) {
      showError(e.message);
      return false;
    }
  }

  const drop = (v) => (v.source ? hide(v) : trash(v));

  async function dropWatched() {
    const v = watching;
    if ((await drop(v)) && watching === v) watching = null;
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
              {#snippet lead()}
                <button type="button" class="thumb" onclick={() => watch(v)} aria-label="Watch {v.title} here">
                  <Thumbnail video={v} radius="var(--r-sm)" />
                </button>
              {/snippet}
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
                <Button size="sm" disabled={working.has(v.id)} onclick={() => hide(v)}>Hide</Button>
              {:else}
                <Button size="sm" disabled={working.has(v.id)} onclick={() => drop(v)}>{v.source ? 'Hide' : 'Move to trash'}</Button>
              {/if}
            </ListRow>
          {/each}
        </ul>
      </div>
    {/each}
    {#if groups.length < total}<Button variant="ghost" onclick={showMore}>Show more</Button>{/if}
  </section>
{/if}

<Dialog open={!!watching} size="wide" title={watching?.title} onclose={() => (watching = null)}>
  {#if watching}
    <!-- svelte-ignore a11y_media_has_caption -->
    <video src={videoSrc(watching.id)} controls autoplay playsinline preload="metadata"></video>
    <p class="path">{watching.path}</p>
  {/if}
  {#snippet actions()}
    {#if watching}
      <Button href={editUrl(watching.id)}>Edit</Button>
      <Button disabled={working.has(watching.id)} onclick={dropWatched}>{watching.source ? 'Hide' : 'Move to trash'}</Button>
    {/if}
  {/snippet}
</Dialog>

<style>
  section { display: flex; flex-direction: column; gap: var(--sp-4); }
  h2 { font-size: var(--fs-lg); }
  header p { color: var(--text-2); margin-top: var(--sp-1); max-width: 720px; }
  h3 { font-size: var(--fs-sm); color: var(--text-2); }
  .thumb { display: block; width: 96px; flex: none; padding: 0; border: 0; background: none; cursor: pointer; }
  .link { padding: 0; border: 0; background: none; cursor: pointer; text-align: left; font-weight: inherit; }
  .link:hover { text-decoration: underline; }
  .path { overflow-wrap: anywhere; }
  p.path { color: var(--text-2); font-size: var(--fs-sm); margin-top: var(--sp-2); }
  video { width: 100%; max-height: 60dvh; border-radius: var(--r-sm); background: #000; }
</style>
