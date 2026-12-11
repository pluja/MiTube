<!--
  suggestions: offered as you type (see Combobox); other text is fine too.
  choice: with suggestions, what Enter would take now (see Combobox).
-->
<script>
  import Combobox from './Combobox.svelte';
  let { label, value = $bindable(''), choice = $bindable(''), error = '', hint = '', multiline = false, suggestions, ...rest } = $props();
  const id = $props.id();
  const describedby = $derived(error || hint ? `${id}-msg` : undefined);
</script>

<div class="field" class:invalid={error}>
  <label for={id}>{label}</label>
  {#if multiline}
    <textarea {id} bind:value aria-invalid={error ? 'true' : undefined} aria-describedby={describedby} {...rest}></textarea>
  {:else if suggestions}
    <Combobox {id} bind:value bind:choice {suggestions} aria-invalid={error ? 'true' : undefined} aria-describedby={describedby} {...rest} />
  {:else}
    <input {id} bind:value aria-invalid={error ? 'true' : undefined} aria-describedby={describedby} {...rest} />
  {/if}
  {#if error || hint}<span id="{id}-msg" class="msg">{error || hint}</span>{/if}
</div>

<style>
  .field { display: flex; flex-direction: column; gap: 6px; }
  label { font-size: var(--fs-sm); font-weight: var(--fw-medium); }
  .field :global(input), textarea {
    height: 44px; padding: 0 var(--sp-3); border-radius: var(--r-sm);
    border: 1px solid var(--border-strong); background: var(--bg); font-size: var(--fs-md);
  }
  textarea { height: auto; min-height: 96px; max-height: 50vh; padding: 10px var(--sp-3); resize: vertical; field-sizing: content; line-height: 1.45; }
  .field :global(input):focus, textarea:focus { outline: none; border-color: var(--focus); box-shadow: 0 0 0 1px var(--focus); }
  .field :global(input[readonly]) { background: var(--surface); }
  .msg { font-size: var(--fs-xs); color: var(--text-2); }
  .invalid :global(input), .invalid textarea { border-color: var(--brand); }
  .invalid .msg { color: var(--brand); }
</style>
