<!-- value 0..1; omit for an indeterminate (busy) bar. tone: brand | good | bad -->
<script>
  let { value, tone = 'brand', label = 'Progress' } = $props();
</script>

<div class="bar {tone}" class:indeterminate={value == null} role="progressbar" aria-label={label}
  aria-valuemin="0" aria-valuemax="100" aria-valuenow={value == null ? undefined : Math.round(value * 100)}>
  <span style:--v={value ?? 0.3}></span>
</div>

<style>
  .bar { position: relative; height: 4px; border-radius: 2px; background: var(--surface-hover); overflow: hidden; }
  span { position: absolute; inset: 0; transform-origin: left; transform: scaleX(var(--v)); background: var(--brand); transition: transform 300ms var(--ease); }
  .good span { background: var(--good); }
  .bad span { background: var(--text-2); }
  .indeterminate span { animation: slide 1.2s ease-in-out infinite; }
  @keyframes slide { from { transform: translateX(-100%) scaleX(0.3); } to { transform: translateX(100%) scaleX(0.3); } }
</style>
