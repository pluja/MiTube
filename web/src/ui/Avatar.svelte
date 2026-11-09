<script>
  import { hue } from '../lib/format.js';
  let { name = '', size = 36 } = $props();
  const initials = $derived(name.split(/\s+/).map((w) => w[0]).join('').slice(0, 2).toUpperCase() || '♥');
</script>

<span
  class="avatar"
  style:--size="{size}px"
  style:--h={hue(name)}
  title={name}
  aria-hidden="true">{initials}</span>

<style>
  .avatar {
    display: inline-grid; place-items: center; flex: none;
    width: var(--size); height: var(--size); border-radius: 50%;
    background: hsl(var(--h) 55% 46%); color: #fff;
    font-size: calc(var(--size) * 0.4); font-weight: var(--fw-medium);
    user-select: none;
  }
</style>
