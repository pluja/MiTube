<!--
  A chip that picks one value. The native picker opens over it, so phones get
  their own, and a scrolling ChipBar can't clip the list.
  options: [{ value, label?, count? }]; "" is `any`. name: what a screen reader
  calls it, when label is a choice rather than a name.
-->
<script>
  import Chip from './Chip.svelte';
  import Icon from './Icon.svelte';

  let { label, name = label, any, value = '', options = [], onchange } = $props();
  const listed = $derived(!value || options.some((o) => o.value === value) ? options : [{ value }, ...options]);
  const shown = $derived(listed.find((o) => o.value === value)?.label ?? value);
</script>

<Chip tag="label" selected={!!value}>
  <span>{value ? shown : label}</span>
  <Icon name="chevron-down" size={18} />
  <select {value} aria-label={name} onchange={(e) => onchange(e.currentTarget.value)}>
    <option value="">{any}</option>
    {#each listed as o (o.value)}
      <option value={o.value}>{o.label ?? o.value}{o.count ? ` (${o.count})` : ''}</option>
    {/each}
  </select>
</Chip>

<style>
  span { margin-right: 2px; max-width: 220px; overflow: hidden; text-overflow: ellipsis; }
  select { position: absolute; inset: 0; width: 100%; opacity: 0; cursor: pointer; font-size: var(--fs-md); }
</style>
