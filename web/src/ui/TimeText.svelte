<!-- Text where timestamps like 2:15 are links that call onseek(seconds). -->
<script>
  import { timeParts } from '../lib/format.js';
  let { text = '', onseek } = $props();
</script>

{#each timeParts(text) as p}{#if p.t != null && onseek}<button class="stamp" type="button" onclick={(e) => { e.stopPropagation(); onseek(p.t); }}>{p.text}</button>{:else}{p.text}{/if}{/each}

<style>
  .stamp { border: 0; padding: 0; background: none; color: var(--focus); cursor: pointer; font: inherit; }
  .stamp:hover { text-decoration: underline; }
</style>
