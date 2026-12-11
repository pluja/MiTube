<!--
  A text input suggesting from suggestions as you type, forgiving typos. The
  best match is highlighted, so Enter takes it, and the list ends with what
  was typed, to add it as new; with nothing matching there's no list and
  Enter keeps what's typed. A pick sets value, then calls onpick(it). Enter
  then goes on to onkeydown and the field's default (a form submits), so one
  key picks a name and saves it. A click only picks; Escape closes the list.
  Leaving the field takes the highlighted suggestion too, as Enter would,
  unless nothing was typed (↓ on an empty field only shows them all).
  choice: what Enter or leaving would take now, for a button to name it.
  anchor: what the list lines up under (default: the input).
  prefix: shown before each suggestion, and ignored at the start of what's typed.
  rest: on the input, which takes its look from the field around it.
-->
<script>
  import Popup from './Popup.svelte';
  import OptionList from './OptionList.svelte';
  import { suggest } from '../lib/fuzzy.js';

  let { value = $bindable(''), choice = $bindable(''), suggestions = [], prefix = '', anchor, onpick, onkeydown, oninput, onblur, ...rest } = $props();
  const listId = $props.id();
  const LIMIT = 50;
  const PAGE = 10;
  const ADD = 'Add “';

  let input = $state();
  let open = $state(false);
  let everything = $state(false); // opened with ↓ on an empty field: all suggestions, not just matches
  let active = $state(0);

  const query = $derived(prefix && value.trimStart().startsWith(prefix) ? value.trimStart().slice(prefix.length) : value);
  const entries = $derived(open && (everything || query.trim()) ? suggest(query, suggestions, LIMIT) : []);
  const items = $derived(entries.map(({ value: text, range, isNew }) => (isNew
    ? { text: `${ADD}${prefix}${text}” as new`, range: [ADD.length, ADD.length + prefix.length + text.length], divider: true }
    : { text: prefix + text, range: range && [range[0] + prefix.length, range[1] + prefix.length] })));
  const shown = $derived(entries.length > 0);
  const highlighted = $derived(shown ? entries[active]?.value : undefined);
  $effect(() => { choice = highlighted ?? value; });
  const moves = { ArrowDown: 1, ArrowUp: -1, PageDown: PAGE, PageUp: -PAGE };

  function pick(index) {
    const picked = entries[index]?.value;
    if (picked === undefined) return;
    value = picked;
    open = false;
    onpick?.(picked);
  }

  // Whether the key was used up here. Enter picks, then goes on all the same.
  function key(e) {
    if (!shown) {
      if (e.key !== 'ArrowDown' || !suggestions.length) return false;
      open = true;
      everything = true;
      active = 0;
      return true;
    }
    if (e.key === 'Escape' || (e.key === 'ArrowUp' && e.altKey)) open = false;
    else if (moves[e.key]) active = Math.min(Math.max(active + moves[e.key], 0), entries.length - 1);
    else {
      if (e.key === 'Enter') pick(active);
      else if (e.key === 'Tab') open = false;
      return false;
    }
    return true;
  }

  function keydown(e) {
    if (!e.ctrlKey && !e.metaKey && key(e)) {
      e.preventDefault();
      // Escape here closes only the list, not a dialog around it.
      e.stopPropagation();
      return;
    }
    onkeydown?.(e);
  }
</script>

<input bind:this={input} bind:value role="combobox" aria-autocomplete="list" aria-expanded={shown}
  aria-controls={shown ? listId : undefined} aria-activedescendant={shown ? `${listId}-${active}` : undefined}
  autocomplete="off" {...rest}
  oninput={(e) => { open = true; everything = false; active = 0; oninput?.(e); }}
  onkeydown={keydown}
  onblur={(e) => { if (highlighted !== undefined && query.trim()) value = highlighted; open = false; onblur?.(e); }} />
{#if shown}
  <Popup anchor={anchor ?? input}>
    <OptionList id={listId} label="Suggestions" {items} {active} onpick={pick} />
  </Popup>
{/if}
