<!--
  The list inside a Select's or Combobox's Popup. Focus stays on their field,
  which points at the active option (aria-activedescendant): ids are
  `${id}-${index}`.
  items: [{ text, range?, note?, selected?, divider? }]. range: [start, end)
  of text to bold; note: shown at the end, muted; selected: true or false
  gives the list a column for a check mark; divider: a line above it.
  onpick(index) on a click; onhover(index) as the mouse moves over one.
-->
<script>
  import Icon from './Icon.svelte';
  let { id, label, items, active = -1, onpick, onhover } = $props();
  let list = $state();

  const indexOf = (target) => Number(target.closest('[role=option]')?.dataset.index ?? -1);

  // Keeps the active option in view, scrolling only the list, never the page.
  function reveal(option) {
    if (option.offsetTop < list.scrollTop) list.scrollTop = option.offsetTop;
    else if (option.offsetTop + option.offsetHeight > list.scrollTop + list.clientHeight) {
      list.scrollTop = option.offsetTop + option.offsetHeight - list.clientHeight;
    }
  }

  $effect(() => {
    items;
    const option = list.children[active];
    // After the Popup around the list has sized it: its effects run after ours.
    if (option) queueMicrotask(() => reveal(option));
  });

  function pointermove(e) {
    const index = indexOf(e.target);
    if (onhover && e.pointerType === 'mouse' && index >= 0 && index !== active) onhover(index);
  }

  function click(e) {
    const index = indexOf(e.target);
    if (index >= 0) onpick(index);
  }
</script>

<!-- Keys are handled by the field, which keeps focus (the Popup sees to that). -->
<!-- svelte-ignore a11y_click_events_have_key_events -->
<ul {id} role="listbox" aria-label={label} tabindex="-1" bind:this={list} onclick={click} onpointermove={pointermove}>
  {#each items as item, i}
    {@const [start, end] = item.range ?? [0, 0]}
    <li id="{id}-{i}" role="option" aria-selected={i === active} class:active={i === active} class:divider={item.divider} data-index={i}>
      {#if item.selected !== undefined}
        <span class="check">{#if item.selected}<Icon name="check" size={18} />{/if}</span>
      {/if}
      <span class="text">{#if end > start}{item.text.slice(0, start)}<mark>{item.text.slice(start, end)}</mark>{item.text.slice(end)}{:else}{item.text}{/if}</span>
      {#if item.note != null}<span class="note">{item.note}</span>{/if}
    </li>
  {/each}
</ul>

<style>
  ul {
    position: relative; flex: 1 1 auto; min-height: 0; margin: 0; padding: var(--sp-1) 0; list-style: none;
    overflow-y: auto; overscroll-behavior: contain; outline: none;
  }
  ul:empty { padding: 0; }
  li {
    display: flex; align-items: center; gap: var(--sp-2); min-height: 40px; padding: 0 var(--sp-4) 0 var(--sp-3);
    cursor: pointer; font-size: var(--fs-md);
  }
  li:hover { background: var(--surface); }
  li.active { background: var(--surface-hover); }
  li.divider { border-top: 1px solid var(--border); }
  .check { display: grid; place-items: center; width: 18px; flex: none; }
  .text { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  mark { background: none; color: inherit; font-weight: var(--fw-bold); }
  .note { flex: none; color: var(--text-2); font-size: var(--fs-sm); }
  @media (pointer: coarse) { li { min-height: 48px; } }
</style>
