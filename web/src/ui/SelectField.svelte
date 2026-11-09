<script>
  let { label, value = $bindable(), options = [], ...rest } = $props();
  const id = $props.id();
</script>

<div class="field">
  <label for={id}>{label}</label>
  <select {id} bind:value {...rest}>
    {#each options as o}<option value={o.value}>{o.label}</option>{/each}
  </select>
</div>

<style>
  .field { display: flex; flex-direction: column; gap: 6px; }
  label { font-size: var(--fs-sm); font-weight: var(--fw-medium); }
  select {
    height: 44px; padding: 0 var(--sp-3); border-radius: var(--r-sm);
    border: 1px solid var(--border-strong); background: var(--bg); color: var(--text); font: inherit; font-size: var(--fs-md);
  }
  select:focus { outline: none; border-color: var(--focus); box-shadow: 0 0 0 1px var(--focus); }
</style>
