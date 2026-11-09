<!--
  A person's photo if they have one (looked up by name, or by account for
  comment authors), otherwise coloured initials.
-->
<script>
  import { hue } from '../lib/format.js';
  import { photoOf } from '../lib/people.js';

  let { name = '', accountId, size = 36, photo } = $props();
  const src = $derived(photo ?? photoOf(name, accountId));
  const initials = $derived(name.split(/\s+/).map((w) => w[0]).join('').slice(0, 2).toUpperCase() || '♥');
</script>

{#if src}
  <img class="avatar" {src} alt="" title={name} style:--size="{size}px" loading="lazy" />
{:else}
  <span class="avatar" style:--size="{size}px" style:--h={hue(name)} title={name} aria-hidden="true">{initials}</span>
{/if}

<style>
  .avatar {
    display: inline-grid; place-items: center; flex: none;
    width: var(--size); height: var(--size); border-radius: 50%; object-fit: cover;
    background: hsl(var(--h, 0) 55% 46%); color: #fff;
    font-size: calc(var(--size) * 0.4); font-weight: var(--fw-medium);
    user-select: none;
  }
</style>
