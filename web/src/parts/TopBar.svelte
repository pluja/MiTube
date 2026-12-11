<script>
  import Button from '../ui/Button.svelte';
  import Logo from '../ui/Logo.svelte';
  import SearchBox from './SearchBox.svelte';
  import Menu from '../ui/Menu.svelte';
  import MenuItem from '../ui/MenuItem.svelte';
  import Avatar from '../ui/Avatar.svelte';
  import { session, isAdmin, logout } from '../lib/session.svelte.js';
  import { theme, toggleTheme } from '../lib/theme.svelte.js';
  import { tasksUrl } from '../lib/router.svelte.js';

  let { onmenu } = $props();
  let mobileSearch = $state(false);
</script>

<header class="topbar">
  {#if mobileSearch}
    <Button variant="ghost" icon="back" label="Back" onclick={() => (mobileSearch = false)} />
    <SearchBox autofocus onsubmit={() => (mobileSearch = false)} />
  {:else}
    <div class="start">
      <Button variant="ghost" icon="menu" label="Menu" onclick={onmenu} />
      <Logo />
    </div>
    <div class="center"><SearchBox /></div>
    <div class="end">
      <span class="search-toggle">
        <Button variant="ghost" icon="search" label="Search" onclick={() => (mobileSearch = true)} />
      </span>
      {#if isAdmin()}<Button variant="ghost" icon="video-add" label="Upload videos" href="/upload" />{/if}
      <Button variant="ghost" icon={theme.value === 'dark' ? 'sun' : 'moon'}
        label={theme.value === 'dark' ? 'Light theme' : 'Dark theme'} onclick={toggleTheme} />
      <Menu>
        {#snippet trigger({ toggle })}
          <button class="me" type="button" onclick={toggle} aria-label="Account menu"><Avatar name={session.user?.name} accountId={session.user?.id} size={32} /></button>
        {/snippet}
        <div class="who"><Avatar name={session.user?.name} accountId={session.user?.id} size={40} /><div><b>{session.user?.name}</b><span>{isAdmin() ? 'Admin' : 'Family'}</span></div></div>
        {#if isAdmin()}
          <MenuItem icon="group" href="/admin">Family &amp; sharing</MenuItem>
          <MenuItem icon="schedule" href={tasksUrl()}>Tasks</MenuItem>
          {#if import.meta.env.DEV}
            <MenuItem icon="palette" href="/styleguide">Design system</MenuItem>
          {/if}
        {/if}
        <MenuItem icon="logout" onclick={logout}>Sign out</MenuItem>
      </Menu>
    </div>
  {/if}
</header>

<style>
  .topbar {
    position: sticky; top: 0; z-index: 50;
    display: flex; align-items: center; justify-content: space-between; gap: var(--sp-4);
    --edge: var(--sp-4);
    height: var(--topbar-h); padding: var(--safe-top) calc(var(--edge) + var(--safe-right)) 0 calc(var(--edge) + var(--safe-left));
    background: var(--bg-overlay); backdrop-filter: blur(12px);
  }
  .start, .end { display: flex; align-items: center; gap: var(--sp-2); flex: none; }
  .center { flex: 1; display: flex; justify-content: center; }
  .search-toggle { display: none; }
  .me { border: 0; padding: 4px; background: none; border-radius: 50%; cursor: pointer; margin-left: var(--sp-1); }
  .who { display: flex; gap: var(--sp-3); align-items: center; padding: var(--sp-2) var(--sp-4) var(--sp-3); border-bottom: 1px solid var(--border); margin-bottom: var(--sp-2); }
  .who b { display: block; font-size: var(--fs-md); }
  .who span { color: var(--text-2); font-size: var(--fs-xs); }
  @media (max-width: 655px) {
    .topbar { --edge: var(--sp-2); }
    .center { display: none; }
    .search-toggle { display: contents; }
  }
</style>
