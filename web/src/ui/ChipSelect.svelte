<!--
  A chip that picks one value, from a list no scrolling ChipBar can clip.
  options: [{ value, label?, count? }]; "" is `any`. name: what a screen
  reader calls it, when label is a choice rather than a name.
-->
<script>
  import Chip from './Chip.svelte';
  import Icon from './Icon.svelte';
  import Select from './Select.svelte';

  let { label, name = label, any, value = '', options = [], onchange } = $props();
  const listed = $derived(!value || options.some((o) => o.value === value) ? options : [{ value }, ...options]);
  const choices = $derived([{ value: '', label: any }, ...listed]);
  const shown = $derived(listed.find((o) => o.value === value)?.label ?? value);
</script>

<Select {value} options={choices} {name} {onchange}>
  {#snippet trigger(attrs)}
    <Chip {...attrs} selected={!!value}>
      <span>{value ? shown : label}</span>
      <Icon name="chevron-down" size={18} />
    </Chip>
  {/snippet}
</Select>

<style>
  span { margin-right: 2px; max-width: 220px; overflow: hidden; text-overflow: ellipsis; }
</style>
