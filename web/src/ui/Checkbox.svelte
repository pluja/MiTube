<script>
  let { label, checked = $bindable(false), hint = '', ...rest } = $props();
</script>

<label class="check">
  <input type="checkbox" bind:checked {...rest} />
  <span><span class="label">{label}</span>{#if hint}<span class="hint">{hint}</span>{/if}</span>
</label>

<style>
  .check { display: flex; gap: var(--sp-3); align-items: flex-start; cursor: pointer; }
  input { width: 20px; height: 20px; margin: 0; accent-color: var(--text); flex: none; cursor: pointer; }
  .label { display: block; font-size: var(--fs-sm); font-weight: var(--fw-medium); }
  .hint { display: block; font-size: var(--fs-xs); color: var(--text-2); margin-top: 2px; }
</style>
