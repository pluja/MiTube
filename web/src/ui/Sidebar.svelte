<!--
  variant: full (desktop panel) | rail (icon strip) | drawer (overlay)
-->
<script>
  import Icon from './Icon.svelte';
  import Avatar from './Avatar.svelte';
  import Button from './Button.svelte';
  import Logo from './Logo.svelte';
  import { route, filterUrl, playlistUrl, personUrl } from '../lib/router.svelte.js';
  import { offlineSupported } from '../lib/offline.svelte.js';
  import { store, rescan } from '../lib/store.svelte.js';
  import { showToast } from '../lib/toast.svelte.js';
  import { isAdmin } from '../lib/session.svelte.js';

  let { variant = 'full', onclose } = $props();
  let scanning = $state(false);

  const current = $derived(route.path + route.search);

  async function doRescan() {
    scanning = true;
    await rescan();
    scanning = false;
    showToast('Library rescanned');
  }
</script>

{#snippet item(href, label, icon, avatar = false, count = 0)}
  {@const active = current === href}
  <a {href} class="item" class:active aria-current={active ? 'page' : undefined}>
    {#if avatar}<Avatar name={label} size={24} />{:else}<Icon name={icon} />{/if}
    <span>{label}</span>
    {#if count}<b class="count">{count}</b>{/if}
  </a>
{/snippet}

<nav class="sidebar {variant}" aria-label="Main">
  {#if variant === 'drawer'}
    <div class="drawer-head">
      <Button variant="ghost" icon="menu" label="Close menu" onclick={onclose} />
      <Logo />
    </div>
  {/if}

  {@render item('/', 'Home', 'home')}
  {@render item('/events', 'Events', 'calendar')}
  {#if variant === 'rail'}
    {@render item('/styleguide', 'Design', 'palette')}
  {:else}
    {#if store.people.length}
      <hr /><h4>People</h4>
      {#each store.people.slice(0, 5) as p (p.name)}
        {@render item(personUrl(p.name), p.name, '', true)}
      {/each}
      {@render item('/people', store.people.length > 5 ? `Show all ${store.people.length}` : 'All people', 'group')}
    {/if}
    {#if store.playlists.length}
      <hr /><h4>Playlists</h4>
      {#each store.playlists as p (p.id)}
        {@render item(playlistUrl(p.id), p.title, p.visibility === 'private' ? 'lock' : 'playlist')}
      {/each}
    {/if}
    {#if store.facets.years.length}
      <hr /><h4>Years</h4>
      {#each store.facets.years as y (y.value)}
        {@render item(filterUrl('year', y.value), y.value, 'calendar')}
      {/each}
    {/if}
    <hr />
    {#if offlineSupported}{@render item('/offline', 'Saved offline', 'offline')}{/if}
    {#if isAdmin()}
      {@render item('/inbox', 'Inbox', 'inbox', false, store.inbox)}
      {@render item('/admin', 'Family & sharing', 'group')}
    {/if}
    {@render item('/styleguide', 'Design system', 'palette')}
    {#if isAdmin()}
      <button class="item" type="button" onclick={doRescan} disabled={scanning}>
        <Icon name="refresh" /><span>{scanning ? 'Scanning…' : 'Rescan library'}</span>
      </button>
    {/if}
    <p class="foot">Your memories, on your server.</p>
  {/if}
</nav>

<style>
  .sidebar {
    display: flex; flex-direction: column; gap: 2px;
    padding: var(--sp-3); background: var(--bg); overflow-y: auto; scrollbar-width: thin;
  }
  .full, .rail { position: sticky; top: var(--topbar-h); height: calc(100dvh - var(--topbar-h)); flex: none; }
  .full { width: var(--sidebar-w); }
  .drawer {
    position: fixed; inset: 0 auto 0 0; z-index: 200; width: var(--sidebar-w);
    padding-top: 0; animation: slide 200ms var(--ease);
  }
  .drawer-head { display: flex; align-items: center; gap: var(--sp-2); height: var(--topbar-h); margin: 0 0 var(--sp-2) -4px; }
  @keyframes slide { from { transform: translateX(-100%); } }

  .item {
    display: flex; align-items: center; gap: var(--sp-5); width: 100%;
    height: 40px; padding: 0 var(--sp-3); border: 0; border-radius: var(--r-sm);
    background: none; cursor: pointer; text-align: left; font-size: var(--fs-sm);
  }
  .item span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .item:hover { background: var(--surface); }
  .count { margin-left: auto; padding: 0 var(--sp-2); border-radius: var(--r-pill); background: var(--brand); color: #fff; font-size: var(--fs-xs); }
  .item.active { background: var(--surface); font-weight: var(--fw-medium); }
  .item.active:hover { background: var(--surface-hover); }

  .rail { width: var(--rail-w); padding: var(--sp-1); }
  .rail .item { flex-direction: column; justify-content: center; gap: 6px; height: 74px; padding: 0; font-size: 10px; }
  .rail .item.active { background: none; }
  .rail .item:hover { background: var(--surface); }

  hr { width: 100%; border: 0; border-top: 1px solid var(--border); margin: var(--sp-3) 0; }
  h4 { margin: 0 0 var(--sp-1); padding: 0 var(--sp-3); font-size: var(--fs-md); font-weight: var(--fw-bold); }
  .foot { padding: var(--sp-4) var(--sp-3); color: var(--text-2); font-size: var(--fs-xs); }
</style>
