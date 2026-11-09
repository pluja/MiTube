<!-- Small status card while uploads run and you're on another page. -->
<script>
  import ProgressBar from '../ui/ProgressBar.svelte';
  import Icon from '../ui/Icon.svelte';
  import { uploads } from '../lib/uploads.svelte.js';
  import { route } from '../lib/router.svelte.js';

  const open = $derived(uploads.filter((u) => u.state !== 'done'));
  const total = $derived(open.reduce((n, u) => n + u.size, 0));
  const sent = $derived(open.reduce((n, u) => n + u.sent, 0));
  const failed = $derived(open.filter((u) => u.state === 'failed').length);
  const waiting = $derived(open.filter((u) => u.state === 'uploaded' && !u.publish).length);
  const uploading = $derived(open.filter((u) => u.state === 'queued' || u.state === 'uploading').length);
  const text = $derived(
    failed ? `${failed} upload${failed > 1 ? 's' : ''} failed`
    : uploading ? `Uploading ${uploading} video${uploading > 1 ? 's' : ''} · ${Math.floor((sent / total) * 100)}%`
    : waiting ? `${waiting} video${waiting > 1 ? 's' : ''} ready to publish`
    : 'Publishing…');
</script>

{#if open.length && route.path !== '/upload'}
  <a class="tray" href="/upload">
    <Icon name={failed ? 'warning' : 'upload'} size={20} />
    <div class="body">
      <span>{text}</span>
      {#if uploading}<ProgressBar value={sent / total} />{/if}
    </div>
  </a>
{/if}

<style>
  .tray {
    position: fixed; left: var(--sp-4); bottom: var(--sp-4); z-index: 90; width: 300px;
    display: flex; align-items: center; gap: var(--sp-3); padding: var(--sp-3) var(--sp-4);
    border-radius: var(--r-md); background: var(--bg); box-shadow: var(--shadow), 0 0 0 1px var(--border);
  }
  .tray:hover { background: var(--surface); }
  .body { flex: 1; display: flex; flex-direction: column; gap: 6px; font-size: var(--fs-sm); font-weight: var(--fw-medium); }
  @media (max-width: 655px) { .tray { left: var(--sp-2); right: var(--sp-2); width: auto; bottom: calc(var(--sp-2) + 72px); } }
</style>
