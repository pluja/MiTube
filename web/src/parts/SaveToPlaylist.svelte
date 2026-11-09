<!-- "Save" menu on the watch page (admin): tick playlists, or start a new one. -->
<script>
  import Menu from '../ui/Menu.svelte';
  import MenuItem from '../ui/MenuItem.svelte';
  import Button from '../ui/Button.svelte';
  import PlaylistDialog from './PlaylistDialog.svelte';
  import { store } from '../lib/store.svelte.js';
  import { addVideo, removeVideo, create } from '../lib/playlists.js';
  import { showToast } from '../lib/toast.svelte.js';

  let { videoId } = $props();
  let creating = $state(false);

  async function toggle(p) {
    const inList = p.videos.includes(videoId);
    try {
      await (inList ? removeVideo(p, videoId) : addVideo(p, videoId));
      showToast(inList ? `Removed from ${p.title}` : `Saved to ${p.title}`);
    } catch (e) {
      showToast(e.message);
    }
  }

  async function createWith(title, description) {
    const p = await create(title, description, [videoId]);
    showToast(`Saved to ${p.title}`);
  }
</script>

<Menu>
  {#snippet trigger({ toggle: open })}<Button icon="playlist-add" onclick={open}>Save</Button>{/snippet}
  {#each store.playlists as p (p.id)}
    <MenuItem icon={p.videos.includes(videoId) ? 'check' : 'playlist'} onclick={() => toggle(p)}>{p.title}</MenuItem>
  {/each}
  <MenuItem icon="playlist-add" onclick={() => (creating = true)}>New playlist…</MenuItem>
</Menu>
<PlaylistDialog bind:open={creating} onsubmit={createWith} />
