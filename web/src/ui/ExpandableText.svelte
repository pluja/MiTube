<!-- With onseek, timestamps in the text become links. -->
<script>
  import TimeText from './TimeText.svelte';
  let { text = '', lines = 3, onseek, children } = $props();
  let open = $state(false);
  let el = $state();
  let overflowing = $state(false);

  // Measured again when the width changes: a turned phone fits more per line.
  $effect(() => {
    text; open;
    if (!el || open) return;
    const measure = () => (overflowing = el.scrollHeight > el.clientHeight + 1);
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  });
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="box" class:open class:clickable={overflowing && !open} onclick={() => overflowing && (open = true)}>
  {@render children?.()}
  <p bind:this={el} class="text" style:--lines={lines}><TimeText {text} {onseek} /></p>
  {#if overflowing && !open}
    <button class="more" type="button">…more</button>
  {:else if open}
    <button class="more" type="button" onclick={(e) => { e.stopPropagation(); open = false; }}>Show less</button>
  {/if}
</div>

<style>
  .box { background: var(--surface); border-radius: var(--r-md); padding: var(--sp-3); font-size: var(--fs-sm); }
  .clickable { cursor: pointer; }
  .clickable:hover { background: var(--surface-hover); }
  .text {
    white-space: pre-wrap; overflow-wrap: anywhere;
    display: -webkit-box; -webkit-line-clamp: var(--lines); line-clamp: var(--lines); -webkit-box-orient: vertical; overflow: hidden;
  }
  .open .text { display: block; }
  .more { background: none; border: 0; padding: 0; margin-top: var(--sp-2); font-weight: var(--fw-bold); cursor: pointer; }
</style>
