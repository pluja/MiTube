<!--
  Chips you can add (Enter, comma, or pick a suggestion) and remove
  (× or Backspace). Used for people and tags.
-->
<script>
  import Icon from './Icon.svelte';
  let { label, values = $bindable([]), suggestions = [], placeholder = '', prefix = '', hint = '' } = $props();
  const id = $props.id();
  let text = $state('');

  const has = (v) => values.some((x) => x.toLowerCase() === v.toLowerCase());
  const options = $derived(suggestions.filter((s) => !has(s)).slice(0, 50));

  function add(v) {
    v = v.trim().replace(/,+$/, '').replace(/^#/, '').trim();
    if (v && !has(v)) values = [...values, v];
    text = '';
  }

  function onkeydown(e) {
    if (e.key === 'Enter' || e.key === ',') {
      e.preventDefault();
      add(text);
    } else if (e.key === 'Backspace' && !text && values.length) {
      values = values.slice(0, -1);
    }
  }

  // Picking from the suggestion list should add it straight away.
  function oninput(e) {
    if (e.inputType === 'insertReplacementText' || (e.inputType == null && options.includes(text))) add(text);
  }
</script>

<div class="field">
  <label for={id}>{label}</label>
  <div class="box">
    {#each values as v, i (v)}
      <span class="chip">{prefix}{v}<button type="button" aria-label="Remove {v}" onclick={() => (values = values.filter((_, j) => j !== i))}><Icon name="close" size={16} /></button></span>
    {/each}
    <input {id} bind:value={text} {onkeydown} {oninput} onblur={() => add(text)} list="{id}-list"
      placeholder={values.length ? '' : placeholder} autocomplete="off" />
  </div>
  {#if hint}<span class="hint">{hint}</span>{/if}
  <datalist id="{id}-list">{#each options as o}<option value={o}></option>{/each}</datalist>
</div>

<style>
  .field { display: flex; flex-direction: column; gap: 6px; }
  label { font-size: var(--fs-sm); font-weight: var(--fw-medium); }
  .box {
    display: flex; flex-wrap: wrap; gap: 6px; align-items: center; min-height: 44px; padding: 5px var(--sp-2);
    border: 1px solid var(--border-strong); border-radius: var(--r-sm); background: var(--bg); cursor: text;
  }
  .box:focus-within { border-color: var(--focus); box-shadow: 0 0 0 1px var(--focus); }
  .chip {
    display: inline-flex; align-items: center; gap: 2px; height: 30px; padding: 0 4px 0 10px;
    border-radius: var(--r-pill); background: var(--surface); font-size: var(--fs-sm); font-weight: var(--fw-medium);
  }
  .chip button { display: grid; place-items: center; width: 22px; height: 22px; padding: 0; border: 0; border-radius: 50%; background: none; cursor: pointer; color: var(--text-2); }
  .chip button:hover { background: var(--surface-hover); color: var(--text); }
  input { flex: 1; min-width: 120px; height: 32px; border: 0; outline: 0; background: transparent; font-size: var(--fs-md); }
  .hint { font-size: var(--fs-xs); color: var(--text-2); }
</style>
