<!-- What goes on in the background, stacked bottom left: uploads, and task runs for admins. -->
<script>
  import UploadTray from './UploadTray.svelte';
  import TaskTray from './TaskTray.svelte';
</script>

<div class="trays">
  <UploadTray />
  <TaskTray />
</div>

<style>
  .trays {
    position: fixed; left: calc(var(--sp-4) + var(--safe-left)); bottom: calc(var(--sp-4) + var(--safe-bottom)); z-index: 90; width: 300px;
    display: flex; flex-direction: column; gap: var(--sp-2);
  }
  /* On phones, above the mini-player */
  @media (max-width: 655px) {
    .trays { left: calc(var(--sp-2) + var(--safe-left)); right: calc(var(--sp-2) + var(--safe-right)); width: auto; bottom: calc(var(--sp-2) + 72px + var(--safe-bottom)); }
  }
</style>
