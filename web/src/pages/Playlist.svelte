<script>
  import { untrack } from 'svelte';
  import Button from '../ui/Button.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import VideoCard from '../ui/VideoCard.svelte';
  import Badge from '../ui/Badge.svelte';
  import Menu from '../ui/Menu.svelte';
  import MenuItem from '../ui/MenuItem.svelte';
  import PlaylistDialog from '../parts/PlaylistDialog.svelte';
  import GuestLinkDialog from '../parts/GuestLinkDialog.svelte';
  import { api } from '../lib/api.js';
  import { isAdmin } from '../lib/session.svelte.js';
  import { navigate, setTitle, watchUrl } from '../lib/router.svelte.js';
  import { store } from '../lib/store.svelte.js';
  import { saveVideos, describe, visibilityLabel } from '../lib/playlists.js';
  import { insertAt, moveTo } from '../lib/order.js';
  import { oneAtATime } from '../lib/fetching.js';
  import { relTime, plural } from '../lib/format.js';
  import { showError, showUndo } from '../lib/toast.svelte.js';
  import { confirmDialog } from '../lib/confirm.svelte.js';

  let { id } = $props();
  let data = $state(null);
  let error = $state('');
  let editing = $state(false);
  let sharing = $state(false);

  // Changes to the videos show at once, and are saved one at a time, each
  // with the order as it is by then, so quick clicks build on each other.
  // Until the last is saved, a fetch has an older order: it isn't shown.
  let unsaved = 0;
  const load = () => api.playlist(id).then((r) => { if (!unsaved) data = r; }, (e) => (error = e.message));
  $effect(() => { store.version; untrack(load); }); // refresh after edits

  const saveInTurn = oneAtATime(() => saveVideos(data.playlist));
  async function changeVideos(items) {
    data.items = items;
    data.playlist.videos = items.map((v) => v.id);
    data.playlist.count = items.length;
    unsaved++;
    let failed = false;
    try {
      await saveInTurn();
    } catch (e) {
      failed = true;
      showError(e.message);
    }
    unsaved--;
    if (failed && !unsaved) load(); // the order the server kept
  }

  const moveVideo = (from, to) => changeVideos(moveTo(data.items, from, to));

  function removeVideo(v, at) {
    changeVideos(data.items.filter((x) => x.id !== v.id));
    showUndo(`Removed "${v.title}"`, () => {
      if (!data.items.some((x) => x.id === v.id)) return changeVideos(insertAt(data.items, v, at));
    });
  }
  $effect(() => { if (data) setTitle(data.playlist.title); });

  const p = $derived(data?.playlist);

  async function run(action) {
    try { await action(); } catch (e) { showError(e.message); }
  }

  async function remove() {
    const question = { title: `Delete the playlist "${p.title}"?`, message: 'The videos themselves stay.', confirmLabel: 'Delete playlist', danger: true };
    if (!(await confirmDialog(question))) return;
    await run(async () => {
      await api.deletePlaylist(id);
      store.playlists = store.playlists.filter((x) => x.id !== id);
      navigate('/', { replace: true });
    });
  }
</script>

{#if error}
  <EmptyState icon="playlist" title="This playlist isn't available">{error}</EmptyState>
{:else if p}
  <div class="playlist">
    <aside class="cover">
      {#if p.thumb}<img src={p.thumb} alt="" />{:else}<div class="blank"></div>{/if}
      <h1>{p.title}</h1>
      <p class="meta">
        <Badge tone={p.visibility === 'private' ? 'neutral' : 'good'}>{visibilityLabel(p)}</Badge>
        {p.mine ? 'Yours' : `By ${p.owner}`} · {plural(p.count, 'video')} · updated {relTime(p.updated)}
      </p>
      {#if p.description}<p class="desc">{p.description}</p>{/if}
      <div class="actions">
        {#if p.count}<Button variant="filled" icon="play" href={watchUrl(p.videos[0], id)}>Play all</Button>{/if}
        {#if isAdmin() && p.count}
          <Button variant="ghost" icon="share" label="Share with a guest" onclick={() => (sharing = true)} />
        {/if}
        {#if p.canEdit}
          <Button variant="ghost" icon="edit" label="Edit name" onclick={() => (editing = true)} />
          <Button variant="ghost" icon="delete" label="Delete playlist" onclick={remove} />
        {/if}
      </div>
    </aside>

    <ol class="items">
      {#each data.items as v, i (v.id)}
        <li>
          <span class="n">{i + 1}</span>
          <div class="card"><VideoCard video={v} variant="compact" /></div>
          {#if p.canEdit}
            <div class="tools">
              <Button variant="ghost" size="sm" icon="chevron-up" label="Move up" disabled={i === 0} onclick={() => moveVideo(i, i - 1)} />
              <Button variant="ghost" size="sm" icon="chevron-down" label="Move down" disabled={i === data.items.length - 1} onclick={() => moveVideo(i, i + 1)} />
              {#if data.items.length > 1}
                <Menu>
                  {#snippet trigger({ toggle })}<Button variant="ghost" size="sm" icon="more" label="Move to top or bottom" onclick={toggle} />{/snippet}
                  {#if i > 0}<MenuItem icon="chevron-up" onclick={() => moveVideo(i, 0)}>Move to top</MenuItem>{/if}
                  {#if i < data.items.length - 1}<MenuItem icon="chevron-down" onclick={() => moveVideo(i, data.items.length - 1)}>Move to bottom</MenuItem>{/if}
                </Menu>
              {/if}
              <Button variant="ghost" size="sm" icon="close" label="Remove from playlist" onclick={() => removeVideo(v, i)} />
            </div>
          {/if}
        </li>
      {:else}
        <EmptyState icon="playlist" title="No videos yet">Use <b>Save</b> on any video to add it here.</EmptyState>
      {/each}
    </ol>
  </div>

  <PlaylistDialog bind:open={editing} title="Edit playlist" submitLabel="Save" initial={p}
    canChangeVisibility={p.mine} onsubmit={(fields) => describe(p, fields)} />
  {#if isAdmin()}<GuestLinkDialog bind:open={sharing} target={{ playlistId: p.id, title: p.title }} />{/if}
{/if}

<style>
  .playlist { display: grid; grid-template-columns: 360px minmax(0, 1fr); gap: var(--sp-5); max-width: 1280px; margin: 0 auto; padding: var(--sp-5) var(--gutter) var(--sp-6); align-items: start; }
  .cover {
    position: sticky; top: calc(var(--topbar-h) + var(--sp-4)); display: flex; flex-direction: column; gap: var(--sp-3);
    padding: var(--sp-5); border-radius: var(--r-md); background: var(--surface);
  }
  .cover img, .blank { width: 100%; aspect-ratio: 16 / 9; object-fit: cover; border-radius: var(--r-md); background: var(--surface-hover); }
  h1 { font-size: var(--fs-xl); }
  .meta { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); color: var(--text-2); font-size: var(--fs-sm); }
  .desc { white-space: pre-wrap; font-size: var(--fs-sm); }
  .actions { display: flex; gap: var(--sp-2); align-items: center; }
  .items { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  li { display: flex; align-items: center; gap: var(--sp-3); padding: var(--sp-2); border-radius: var(--r-md); }
  li:hover { background: var(--surface); }
  .n { width: 24px; text-align: center; color: var(--text-2); font-size: var(--fs-sm); flex: none; }
  .card { flex: 1; min-width: 0; }
  .tools { display: flex; flex: none; }
  @media (max-width: 900px) {
    .playlist { grid-template-columns: 1fr; }
    .cover { position: static; }
  }
</style>
