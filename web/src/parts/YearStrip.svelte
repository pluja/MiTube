<!--
  How many videos each year has, one bar a year; a bar opens its year.
  years: [{ value: '1996', count }], as the facets give them.
-->
<script>
  import Shelf from './Shelf.svelte';
  import { plural } from '../lib/format.js';
  import { filterUrl } from '../lib/router.svelte.js';

  let { years } = $props();

  // Every year from the first to the last, so the ones nobody filmed show as gaps.
  const strip = $derived.by(() => {
    const counts = new Map(years.filter((y) => /^\d{4}$/.test(y.value)).map((y) => [Number(y.value), y.count]));
    if (counts.size < 2) return [];
    const first = Math.min(...counts.keys());
    const length = Math.max(...counts.keys()) - first + 1;
    return Array.from({ length }, (_, i) => ({ year: first + i, count: counts.get(first + i) ?? 0 }));
  });
  const most = $derived(Math.max(...strip.map((y) => y.count)));
  const label = (year) => (strip.length <= 12 || year % 10 === 0 ? year : '');
  // Tips (up to ~130px wide) near either end open inwards, so they stay on screen.
  let width = $state(0);
  function side(i) {
    const middle = ((i + 0.5) / strip.length) * width;
    return middle < 72 ? 'start' : width - middle < 72 ? 'end' : '';
  }
</script>

{#if strip.length}
  <Shelf title="Year by year" hint="Pick a year to see what was filmed in it." variant="plain">
    <div class="strip" style:--n={strip.length} bind:clientWidth={width}>
      {#each strip as { year, count }, i (year)}
        {#if count}
          <a href={filterUrl('year', year)} class={side(i)} style:--h="{Math.max(4, (count / most) * 100)}%">
            <i></i><b>{year} · {plural(count, 'video')}</b>
          </a>
        {:else}
          <span title="{year}: no videos"></span>
        {/if}
      {/each}
      {#each strip as { year } (year)}<small><span>{label(year)}</span></small>{/each}
    </div>
  </Shelf>
{/if}

<style>
  .strip {
    display: grid; grid-template-columns: repeat(var(--n), minmax(0, 1fr)); grid-template-rows: 96px 18px;
    column-gap: 2px; padding-top: 28px;
  }
  a, .strip > span { position: relative; display: flex; align-items: flex-end; border-bottom: 1px solid var(--border); }
  i { width: 100%; height: var(--h); border-radius: 4px 4px 0 0; background: var(--text-2); opacity: 0.45; transition: opacity var(--dur), background var(--dur); }
  a:hover i, a:focus-visible i { background: var(--focus); opacity: 1; }
  a:focus-visible { outline: none; }
  b {
    position: absolute; bottom: calc(var(--h) + 6px); left: 50%; z-index: 1; transform: translateX(-50%);
    padding: 2px 8px; border-radius: 6px; background: var(--badge-bg); color: #fff;
    font-size: var(--fs-xs); font-weight: var(--fw-medium); white-space: nowrap; pointer-events: none; opacity: 0;
  }
  .start b { left: 0; transform: none; }
  .end b { left: auto; right: 0; transform: none; }
  a:hover b, a:focus-visible b { opacity: 1; }
  small { position: relative; color: var(--text-2); font-size: var(--fs-xs); font-variant-numeric: tabular-nums; }
  small span { position: absolute; top: 4px; left: 50%; transform: translateX(-50%); white-space: nowrap; }
</style>
