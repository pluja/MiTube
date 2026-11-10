<!-- tone: neutral | good | warn | bad -->
<script>
  let { tone = 'neutral', children } = $props();
</script>

<span class="badge {tone}">{@render children()}</span>

<style>
  .badge {
    display: inline-flex; align-items: center; height: 22px; padding: 0 var(--sp-2); border-radius: var(--r-pill);
    font-size: var(--fs-xs); font-weight: var(--fw-medium); white-space: nowrap;
    background: var(--surface); color: var(--text-2);
  }
  .good { background: color-mix(in srgb, var(--good) 18%, transparent); color: light-dark(#1b7a2e, #6fdc85); }
  .warn { background: color-mix(in srgb, #f2a60c 20%, transparent); color: light-dark(#8a5a00, #ffc95c); }
  .bad { background: color-mix(in srgb, var(--brand) 16%, transparent); color: light-dark(#b3261e, #ff8f80); }
</style>
