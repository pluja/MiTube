<!-- How old someone is in a video: quiet, beside their name. Nothing without a birthday. -->
<script>
  import Icon from './Icon.svelte';
  import { ageAt, personOf } from '../lib/people.js';

  let { name, date } = $props();
  const age = $derived(ageAt(personOf(name)?.birthday, date));
</script>

{#if age != null}
  <span class="age" title="{age} years old in this video"><Icon name="cake" size={12} />{age}</span>
{/if}

<style>
  .age {
    display: inline-flex; align-items: center; gap: 2px; flex: none;
    color: var(--text-2); font-size: var(--fs-xs); font-weight: 400; font-variant-numeric: tabular-nums; white-space: nowrap;
  }
  .age :global(svg) { opacity: 0.85; }
</style>
