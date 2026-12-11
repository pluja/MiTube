<!--
  A titled section of the home page.
  variant: row (scrolls sideways, with arrows for a mouse) | plain
  more: { href, label }, a link to all of it.
  Omit title while it loads: a placeholder stands in.
-->
<script>
  import Button from '../ui/Button.svelte';

  let { title, hint, more, variant = 'row', children } = $props();
  let row = $state();
  let atStart = $state(true);
  let atEnd = $state(true);

  // Also when the mouse comes in: what's in the row may have changed since,
  // and only a mouse gets the arrows.
  function measure() {
    atStart = row.scrollLeft < 1;
    atEnd = row.scrollLeft + row.clientWidth > row.scrollWidth - 1;
  }

  $effect(() => {
    if (variant !== 'row' || !row) return;
    const resized = new ResizeObserver(measure);
    resized.observe(row);
    return () => resized.disconnect();
  });

  const scrollRow = (direction) => row.scrollBy({ left: direction * row.clientWidth, behavior: 'smooth' });
</script>

<section class="shelf" aria-label={title} onpointerenter={variant === 'row' ? measure : null}>
  <header>
    <div>
      {#if title == null}<div class="skeleton heading"></div>{:else}<h2>{title}</h2>{/if}
      {#if hint}<p>{hint}</p>{/if}
    </div>
    <div class="end">
      {#if more}<a href={more.href}>{more.label}</a>{/if}
      {#if variant === 'row' && !(atStart && atEnd)}
        <span class="arrows">
          <Button variant="ghost" size="sm" icon="chevron-left" label="Scroll left" disabled={atStart} onclick={() => scrollRow(-1)} />
          <Button variant="ghost" size="sm" icon="chevron-right" label="Scroll right" disabled={atEnd} onclick={() => scrollRow(1)} />
        </span>
      {/if}
    </div>
  </header>
  <div class={variant} bind:this={row} onscroll={variant === 'row' ? measure : null}>{@render children()}</div>
</section>

<style>
  .shelf { margin-bottom: var(--sp-6); padding-bottom: var(--sp-5); border-bottom: 1px solid var(--border); }
  header { display: flex; align-items: baseline; justify-content: space-between; gap: var(--sp-3); margin-bottom: var(--sp-4); }
  h2 { font-size: var(--fs-lg); }
  .heading { width: min(280px, 60vw); height: 1.4em; font-size: var(--fs-lg); }
  p { margin-top: 2px; color: var(--text-2); font-size: var(--fs-sm); }
  .end { display: flex; align-items: center; gap: var(--sp-3); flex: none; }
  a { color: var(--focus); font-weight: var(--fw-medium); }
  a:hover { text-decoration: underline; }
  .arrows { display: none; }
  @media (hover: hover) and (pointer: fine) { .arrows { display: flex; } }
  .row {
    display: grid; grid-auto-flow: column; grid-auto-columns: var(--item, minmax(260px, calc((100% - 3 * var(--sp-4)) / 4)));
    gap: var(--sp-4); overflow-x: auto; scrollbar-width: thin; padding-bottom: var(--sp-2);
  }
  @media (max-width: 655px) { .row { grid-auto-columns: var(--item-phone, 75%); } }
</style>
