<!--
  A text input suggesting from suggestions as you type, best match first and
  forgiving typos; any other text is fine too. The arrows move through the
  list, Enter or a click picks one (value becomes it, then onpick(it)), and
  Escape closes it. Keys it doesn't use go on to onkeydown, so with nothing
  picked Enter still submits.
  anchor: what the list lines up under (default: the input).
  prefix: shown before each suggestion, and ignored at the start of what's typed.
  rest: on the input, which takes its look from the field around it.
-->
<script>
  import Popup from './Popup.svelte';
  import OptionList from './OptionList.svelte';
  import { rank } from '../lib/fuzzy.js';

  let { value = $bindable(''), suggestions = [], prefix = '', anchor, onpick, onkeydown, oninput, onblur, ...rest } = $props();
  const listId = $props.id();
  const LIMIT = 50;
  const PAGE = 10;

  let input = $state();
  let open = $state(false);
  let everything = $state(false); // opened with ↓ on an empty field: all suggestions, not just matches
  let active = $state(-1); // -1: none, Enter keeps what's typed

  const query = $derived(prefix && value.trimStart().startsWith(prefix) ? value.trimStart().slice(prefix.length) : value);
  const results = $derived(open && (everything || query.trim()) ? rank(query, suggestions).slice(0, LIMIT) : []);
  const items = $derived(results.map((r) => ({
    text: prefix + r.text,
    range: r.range && [r.range[0] + prefix.length, r.range[1] + prefix.length],
  })));
  const shown = $derived(results.length > 0);

  function close() {
    open = false;
    active = -1;
  }

  function pick(index) {
    const picked = results[index]?.text;
    if (picked === undefined) return;
    value = picked;
    close();
    onpick?.(picked);
  }

  function key(e) {
    const last = results.length - 1;
    if (!shown) {
      if (e.key !== 'ArrowDown' || !suggestions.length) return false;
      open = true;
      everything = true;
      active = 0;
      return true;
    }
    if (e.key === 'ArrowDown') active = active < last ? active + 1 : -1;
    else if (e.key === 'ArrowUp' && e.altKey) close();
    else if (e.key === 'ArrowUp') active = active < 0 ? last : active - 1;
    else if (e.key === 'PageDown') active = Math.min(Math.max(active, 0) + PAGE, last);
    else if (e.key === 'PageUp') active = Math.max(active - PAGE, 0);
    else if (e.key === 'Enter' && active >= 0) pick(active);
    else if (e.key === 'Escape') close();
    else {
      // Enter keeps what's typed: the field's own handler takes it from here.
      if (e.key === 'Enter' || e.key === 'Tab') close();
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
  aria-controls={shown ? listId : undefined} aria-activedescendant={shown && active >= 0 ? `${listId}-${active}` : undefined}
  autocomplete="off" {...rest}
  oninput={(e) => { open = true; everything = false; active = -1; oninput?.(e); }}
  onkeydown={keydown}
  onblur={(e) => { close(); onblur?.(e); }} />
{#if shown}
  <Popup anchor={anchor ?? input}>
    <OptionList id={listId} label="Suggestions" {items} {active} onpick={pick} />
  </Popup>
{/if}
