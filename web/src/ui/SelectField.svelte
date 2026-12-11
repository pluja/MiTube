<script>
  import Select from './Select.svelte';
  let { label, value = $bindable(), options = [], ...rest } = $props();
  const id = $props.id();
</script>

<div class="field">
  <label for={id}>{label}</label>
  <Select {id} name={label} bind:value {options} {...rest} />
</div>

<style>
  .field { display: flex; flex-direction: column; gap: 6px; }
  label { font-size: var(--fs-sm); font-weight: var(--fw-medium); }
</style>
