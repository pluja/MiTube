<script>
  import Page from '../ui/Page.svelte';
  import Button from '../ui/Button.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import VideoCard from '../ui/VideoCard.svelte';
  import { offlineSupported, saved, removeOffline } from '../lib/offline.svelte.js';
  import { bytes } from '../lib/format.js';

  const list = $derived(Object.values(saved).sort((a, b) => b.saved.localeCompare(a.saved)));
  const total = $derived(list.reduce((n, s) => n + s.size, 0));
  let free = $state(null);
  $effect(() => {
    list.length;
    navigator.storage?.estimate?.().then((e) => (free = e.quota - e.usage)).catch(() => {});
  });
</script>

<Page title="Saved on this device" docTitle="Offline" width="narrow">
  {#snippet subtitle()}
    <p class="sub">
      Watch these without a connection, like on a plane.
      {#if list.length}Using {bytes(total)}{free != null ? `, ${bytes(free)} free` : ''}.{/if}
    </p>
  {/snippet}

  {#if !offlineSupported}
    <EmptyState icon="cloud-off" title="Not available here">
      Saving for offline needs MiTube to be opened over HTTPS (or on localhost).
    </EmptyState>
  {:else if !list.length}
    <EmptyState icon="offline" title="Nothing saved yet">
      Open a video and choose <b>⋯ → Save for offline</b>. Videos an admin allowed downloading can be saved.
    </EmptyState>
  {:else}
    <ul>
      {#each list as s (s.video.id)}
        <li>
          <div class="card"><VideoCard video={s.video} variant="compact" /></div>
          <span class="size">{bytes(s.size)}</span>
          <Button variant="ghost" icon="delete" label="Remove from this device" onclick={() => removeOffline(s.video.id)} />
        </li>
      {/each}
    </ul>
  {/if}
</Page>

<style>
  .sub { color: var(--text-2); margin-top: var(--sp-2); }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  li { display: flex; align-items: center; gap: var(--sp-3); }
  .card { flex: 1; min-width: 0; }
  .size { color: var(--text-2); font-size: var(--fs-xs); flex: none; }
</style>
