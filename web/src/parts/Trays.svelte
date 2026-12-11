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
    position: fixed; left: var(--sp-4); bottom: calc(var(--sp-4) + env(safe-area-inset-bottom, 0px)); z-index: 90; width: 300px;
    display: flex; flex-direction: column; gap: var(--sp-2);
  }
  /* On phones, above the mini-player */
  @media (max-width: 655px) {
    .trays { left: var(--sp-2); right: var(--sp-2); width: auto; bottom: calc(var(--sp-2) + 72px + env(safe-area-inset-bottom, 0px)); }
  }
</style>
