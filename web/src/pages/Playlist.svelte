<script>
  import Button from '../ui/Button.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import VideoCard from '../ui/VideoCard.svelte';
  import Badge from '../ui/Badge.svelte';
  import PlaylistDialog from '../parts/PlaylistDialog.svelte';
  import GuestLinkDialog from '../parts/GuestLinkDialog.svelte';
  import { api } from '../lib/api.js';
  import { pageData } from '../lib/pageData.svelte.js';
  import { isAdmin } from '../lib/session.svelte.js';
  import { navigate, setTitle, watchUrl } from '../lib/router.svelte.js';
  import { store } from '../lib/store.svelte.js';
  import { move, removeVideo, describe, visibilityLabel } from '../lib/playlists.js';
  import { relTime, plural } from '../lib/format.js';
  import { showToast } from '../lib/toast.svelte.js';

  let { id } = $props();
  const page = pageData('playlist', () => api.playlist(id)); // fetched again after edits too
  const data = $derived(page.data);
  let editing = $state(false);
  let sharing = $state(false);

  $effect(() => { if (data) setTitle(data.playlist.title); });

  const p = $derived(data?.playlist);

  async function run(action) {
    try { await action(); } catch (e) { showToast(e.message); }
  }

  async function remove() {
    if (!confirm(`Delete the playlist "${p.title}"? The videos themselves stay.`)) return;
    await run(async () => {
      await api.deletePlaylist(id);
      store.playlists = store.playlists.filter((x) => x.id !== id);
      navigate('/', { replace: true });
    });
  }
</script>

{#if page.error?.status === 404}
  <EmptyState icon="playlist" title="This playlist isn't available">{page.error.message}</EmptyState>
{:else if page.error}
  <EmptyState icon="warning" title="Couldn't load this playlist">{page.error.message} <Button onclick={page.retry}>Try again</Button></EmptyState>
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
          <div class="card"><VideoCard video={v} variant="compact" href={watchUrl(v.id, id)} /></div>
          {#if p.canEdit}
            <div class="tools">
              <Button variant="ghost" size="sm" icon="chevron-up" label="Move up" disabled={i === 0} onclick={() => run(() => move(p, i, -1))} />
              <Button variant="ghost" size="sm" icon="chevron-down" label="Move down" disabled={i === data.items.length - 1} onclick={() => run(() => move(p, i, 1))} />
              <Button variant="ghost" size="sm" icon="close" label="Remove from playlist" onclick={() => run(() => removeVideo(p, v.id))} />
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
{:else}
  <div class="playlist" aria-hidden="true">
    <div class="cover">
      <div class="skeleton blank"></div>
      <div class="skeleton line heading"></div>
      <div class="skeleton line"></div>
    </div>
    <ol class="items">
      {#each { length: 6 } as _}<li><span class="n"></span><div class="card"><VideoCard variant="compact" /></div></li>{/each}
    </ol>
  </div>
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
  .cover .skeleton { background: var(--surface-hover); }
  .line { width: 50%; height: 1.4em; font-size: var(--fs-sm); }
  .line.heading { width: 80%; font-size: var(--fs-xl); }
  @media (max-width: 900px) {
    .playlist { grid-template-columns: 1fr; }
    .cover { position: static; }
  }
</style>
