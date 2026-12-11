<!--
  Picks one of options, like a <select>, with a list that looks the same in
  every browser. Over 8 options, the list gets a box to filter them that
  forgives typos; it shows the first 100 that match.
  options: [{ value, label?, count? }]; values of any type, compared with ===.
  name: what a screen reader calls it.
  trigger: a snippet given the attributes to spread on your own button;
  without it, a form-field button. rest: on the button (id…).
-->
<script>
  import { flushSync } from 'svelte';
  import Icon from './Icon.svelte';
  import Popup from './Popup.svelte';
  import OptionList from './OptionList.svelte';
  import { fold, rank } from '../lib/fuzzy.js';

  let { value = $bindable(), options = [], name, onchange, trigger, ...rest } = $props();
  const listId = $props.id();
  const FILTER_OVER = 8;
  const PAGE = 10;
  const TYPED_WITHIN = 500; // ms between keys typed as one word
  const SHOWN_AT_MOST = 100; // more is slow to show, and typing finds the rest

  let wrap = $state();
  let button = $state();
  let filterBox = $state();
  let open = $state(false);
  let query = $state('');
  let active = $state(-1);
  let pointer = ''; // what's opening it: 'keyboard', a pointer type, or '' for a click with neither (on its label)
  let typed = '';
  let typedAt = 0;

  const labelOf = (o) => o.label ?? String(o.value);
  const filterable = $derived(options.length > FILTER_OVER);
  const matches = $derived(rank(query, options, labelOf));
  const shown = $derived(matches.slice(0, SHOWN_AT_MOST));
  const items = $derived(shown.map((r) => ({ text: r.text, range: r.range, note: r.option.count, selected: r.option.value === value })));
  const current = $derived(options.find((o) => o.value === value));
  const activeId = $derived(open && active >= 0 ? `${listId}-${active}` : undefined);
  const clampIndex = (i) => Math.min(Math.max(i, 0), shown.length - 1);
  const indexOfValue = () => shown.findIndex((r) => r.option.value === value);
  // After a click, focus goes back to the button without a focus ring.
  const quietly = { focusVisible: false };
  // A tap on the label has no pointer of its own: the screen tells.
  const tapped = () => pointer === 'touch' || (!pointer && matchMedia('(hover: none)').matches);

  function show(at) {
    button = wrap.querySelector('[aria-haspopup]');
    query = '';
    active = clampIndex(at ?? indexOfValue());
    open = true;
    // On touch screens the keyboard would cover the list, so the filter box waits to be tapped.
    if (!filterable || tapped()) {
      button.focus(quietly);
      return;
    }
    // The filter box has to be on screen before it can take focus.
    flushSync();
    filterBox.focus();
  }

  function hide(focusOptions) {
    open = false;
    button?.focus(focusOptions);
  }

  function choose(index, focusOptions) {
    const picked = shown[index]?.option;
    hide(focusOptions);
    if (!picked || picked.value === value) return;
    value = picked.value;
    onchange?.(picked.value);
  }

  // Tab picks the active option and lets focus move on from the button.
  function chooseAndLeave() {
    choose(active);
    flushSync();
  }

  function filter(text) {
    query = text;
    active = clampIndex(text.trim() ? 0 : indexOfValue());
  }

  // One letter again moves on to the next option starting with it, as in a <select>.
  function typeAhead(char) {
    const now = Date.now();
    typed = now - typedAt < TYPED_WITHIN ? typed + char : char;
    typedAt = now;
    const wanted = fold(typed);
    const oneLetter = [...wanted].every((c) => c === wanted[0]);
    const start = oneLetter ? active + 1 : Math.max(active, 0);
    for (let k = 0; k < shown.length; k++) {
      const i = (start + k) % shown.length;
      if (fold(shown[i].text).startsWith(oneLetter ? wanted[0] : wanted)) return i;
    }
    return -1;
  }

  const printable = (e) => e.key.length === 1 && e.key !== ' ' && !e.altKey;

  function keyWhileClosed(e) {
    if (['ArrowDown', 'ArrowUp', 'Enter', ' '].includes(e.key)) show();
    else if (e.key === 'Home') show(0);
    else if (e.key === 'End') show(options.length - 1);
    else if (printable(e) && filterable) {
      show();
      filter(e.key);
    } else if (printable(e)) {
      active = indexOfValue();
      const found = typeAhead(e.key);
      show(found >= 0 ? found : undefined);
    } else return false;
    return true;
  }

  function keyWhileOpen(e) {
    const keys = {
      ArrowDown: () => (active = clampIndex(active + 1)),
      ArrowUp: () => (e.altKey ? choose(active) : (active = clampIndex(active - 1))),
      Home: () => (active = clampIndex(0)),
      End: () => (active = clampIndex(shown.length - 1)),
      PageDown: () => (active = clampIndex(active + PAGE)),
      PageUp: () => (active = clampIndex(active - PAGE)),
      Enter: () => choose(active),
      Escape: () => hide(),
      ...(!filterable && { ' ': () => choose(active) }),
    };
    if (keys[e.key]) {
      keys[e.key]();
      return true;
    }
    if (e.key === 'Tab') chooseAndLeave();
    else if (printable(e) && !filterable) {
      const found = typeAhead(e.key);
      if (found >= 0) active = found;
      return true;
    }
    return false;
  }

  function onkeydown(e) {
    pointer = 'keyboard';
    if (e.ctrlKey || e.metaKey) return;
    if (!(open ? keyWhileOpen(e) : keyWhileClosed(e))) return;
    e.preventDefault();
    // Handled here: the page's own shortcuts (the player's letters) mustn't act on it too.
    e.stopPropagation();
  }

  const attrs = $derived({
    type: 'button',
    role: 'combobox',
    'aria-haspopup': 'listbox',
    'aria-expanded': open,
    'aria-controls': open ? listId : undefined,
    'aria-activedescendant': filterable ? undefined : activeId,
    'aria-label': name,
    onpointerdown: (e) => (pointer = e.pointerType),
    onclick: () => {
      if (open) hide();
      else show();
      pointer = '';
    },
    onkeydown,
    // Space is handled on key down; its key up would click the button again.
    onkeyup: (e) => e.key === ' ' && e.preventDefault(),
    ...rest,
  });

  function focusout(e) {
    if (open && e.relatedTarget && !wrap.contains(e.relatedTarget)) open = false;
  }
</script>

<div class="select" bind:this={wrap} onfocusout={focusout}>
  {#if trigger}
    {@render trigger(attrs)}
  {:else}
    <button class="field" {...attrs}>
      <span class="value">{current ? labelOf(current) : ''}</span>
      <Icon name="chevron-down" size={20} />
    </button>
  {/if}
  {#if open}
    <Popup anchor={button} onoutside={() => hide(quietly)}>
      {#if filterable}
        <label class="filter">
          <Icon name="search" size={20} />
          <input bind:this={filterBox} value={query} oninput={(e) => filter(e.currentTarget.value)} {onkeydown}
            role="combobox" aria-expanded="true" aria-controls={listId} aria-autocomplete="list"
            aria-activedescendant={activeId} aria-label={name} placeholder="Type to search"
            autocomplete="off" spellcheck="false" />
        </label>
      {/if}
      <OptionList id={listId} label={name} {items} {active} onpick={(i) => choose(i, quietly)} onhover={(i) => (active = i)} />
      {#if !shown.length}
        <p class="note">{query.trim() ? `Nothing matches “${query.trim()}”` : 'Nothing to choose from'}</p>
      {:else if matches.length > shown.length}
        <p class="note">{matches.length - shown.length} more: type to narrow them down</p>
      {/if}
    </Popup>
  {/if}
</div>

<style>
  .select { display: contents; }
  .field {
    display: flex; align-items: center; gap: var(--sp-2); width: 100%; height: 44px; padding: 0 var(--sp-2) 0 var(--sp-3);
    border: 1px solid var(--border-strong); border-radius: var(--r-sm); background: var(--bg);
    font-size: var(--fs-md); text-align: left; cursor: pointer;
  }
  .field:focus, .field[aria-expanded="true"] { outline: none; border-color: var(--focus); box-shadow: 0 0 0 1px var(--focus); }
  .value { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .filter {
    display: flex; align-items: center; gap: var(--sp-2); flex: none; margin: var(--sp-2); padding: 0 var(--sp-3);
    height: 40px; border-radius: var(--r-sm); background: var(--surface); color: var(--text-2);
  }
  .filter:focus-within { box-shadow: 0 0 0 2px var(--focus); }
  .filter input {
    flex: 1; min-width: 0; height: 100%; padding: 0; border: 0; outline: 0; background: transparent;
    color: var(--text); font-size: var(--fs-md);
  }
  .note { flex: none; padding: var(--sp-3) var(--sp-4); color: var(--text-2); }
</style>
