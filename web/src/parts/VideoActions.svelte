<!-- Like · Share · Save · ⋯ (edit, download, offline) under the player. -->
<script>
  import Button from '../ui/Button.svelte';
  import Menu from '../ui/Menu.svelte';
  import MenuItem from '../ui/MenuItem.svelte';
  import ProgressBar from '../ui/ProgressBar.svelte';
  import GuestLinkDialog from './GuestLinkDialog.svelte';
  import SaveToPlaylist from './SaveToPlaylist.svelte';
  import { api, originalSrc } from '../lib/api.js';
  import { isAdmin, canDownload } from '../lib/session.svelte.js';
  import { editUrl } from '../lib/router.svelte.js';
  import { likedBy } from '../lib/format.js';
  import { copy } from '../lib/clipboard.js';
  import { showToast } from '../lib/toast.svelte.js';
  import { offlineSupported, saved, saving, saveOffline, removeOffline } from '../lib/offline.svelte.js';

  let { video, social = $bindable() } = $props();
  let guestOpen = $state(false);

  async function toggleLike() {
    const before = social;
    const want = !before.liked;
    // Optimistic: update now, reconcile with the server's answer.
    social = { ...before, liked: want, likes: want ? [...before.likes, 'You'] : before.likes.slice(0, -1) };
    try {
      social = { ...social, ...(await api.like(video.id, want)) };
    } catch (e) {
      social = before;
      showToast(e.message);
    }
  }

  // Family link: only works for people with an account.
  const copyFamilyLink = () => copy(location.origin + location.pathname, 'Link copied (family members only)');

  async function offline() {
    try {
      if (saved[video.id]) { await removeOffline(video.id); showToast('Removed from this device'); }
      else { await saveOffline(video); showToast('Saved. You can watch it offline.'); }
    } catch (e) {
      showToast(e.message);
    }
  }

  const canSaveOffline = $derived(offlineSupported && canDownload(video));
  const showMore = $derived(isAdmin() || canDownload(video));
</script>

<div class="actions">
  <Button icon={social.liked ? 'heart' : 'heart-outline'} onclick={toggleLike} pressed={social.liked}
    label={social.liked ? 'Unlike' : 'Like'} title={likedBy(social.likes)}>{social.likes.length || 'Like'}</Button>

  {#if isAdmin()}
    <Menu>
      {#snippet trigger({ toggle })}<Button icon="share" onclick={toggle}>Share</Button>{/snippet}
      <MenuItem icon="link" onclick={copyFamilyLink}>Copy family link</MenuItem>
      <MenuItem icon="lock" onclick={() => (guestOpen = true)}>Create guest link…</MenuItem>
    </Menu>
  {:else}
    <Button icon="share" onclick={copyFamilyLink}>Share</Button>
  {/if}
  <SaveToPlaylist videoId={video.id} />

  {#if showMore}
    <Menu>
      {#snippet trigger({ toggle })}<Button icon="more" label="More actions" onclick={toggle} />{/snippet}
      {#if isAdmin()}<MenuItem icon="edit" href={editUrl(video.id)}>Edit</MenuItem>{/if}
      {#if canDownload(video)}<MenuItem icon="download" href={originalSrc(video.id)} download>Download original</MenuItem>{/if}
      {#if canSaveOffline && saving[video.id] == null}
        <MenuItem icon={saved[video.id] ? 'cloud-off' : 'offline'} onclick={offline}>
          {saved[video.id] ? 'Remove from this device' : 'Save for offline'}
        </MenuItem>
      {/if}
    </Menu>
  {/if}
</div>

{#if saving[video.id] != null}
  <div class="saving">
    <span>Saving for offline… {Math.floor(saving[video.id] * 100)}%</span>
    <ProgressBar value={saving[video.id]} />
  </div>
{/if}

{#if isAdmin()}<GuestLinkDialog bind:open={guestOpen} target={{ videoId: video.id, title: video.title }} />{/if}

<style>
  .actions { display: flex; flex-wrap: wrap; gap: var(--sp-2); }
  .saving { display: flex; flex-direction: column; gap: 6px; width: 100%; font-size: var(--fs-xs); color: var(--text-2); }
</style>
