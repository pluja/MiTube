<script>
  let { label, value = $bindable(''), error = '', hint = '', ...rest } = $props();
  const id = $props.id();
</script>

<div class="field" class:invalid={error}>
  <label for={id}>{label}</label>
  <input {id} bind:value aria-invalid={error ? 'true' : undefined} aria-describedby="{id}-msg" {...rest} />
  {#if error || hint}<span id="{id}-msg" class="msg">{error || hint}</span>{/if}
</div>

<style>
  .field { display: flex; flex-direction: column; gap: 6px; }
  label { font-size: var(--fs-sm); font-weight: var(--fw-medium); }
  input {
    height: 44px; padding: 0 var(--sp-3); border-radius: var(--r-sm);
    border: 1px solid var(--border-strong); background: var(--bg); font-size: var(--fs-md);
  }
  input:focus { outline: none; border-color: var(--focus); box-shadow: 0 0 0 1px var(--focus); }
  .msg { font-size: var(--fs-xs); color: var(--text-2); }
  .invalid input { border-color: var(--brand); }
  .invalid .msg { color: var(--brand); }
</style>
