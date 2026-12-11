<script>
  import TopBar from './parts/TopBar.svelte';
  import Sidebar from './parts/Sidebar.svelte';
  import Toast from './ui/Toast.svelte';
  import ConfirmDialog from './ui/ConfirmDialog.svelte';
  import Home from './pages/Home.svelte';
  import Watch from './pages/Watch.svelte';
  import Results from './pages/Results.svelte';
  import Styleguide from './pages/Styleguide.svelte';
  import NotFound from './pages/NotFound.svelte';
  import Admin from './pages/Admin.svelte';
  import Login from './pages/Login.svelte';
  import Join from './pages/Join.svelte';
  import Guest from './pages/Guest.svelte';
  import Upload from './pages/Upload.svelte';
  import Edit from './pages/Edit.svelte';
  import Trays from './parts/Trays.svelte';
  import Playlist from './pages/Playlist.svelte';
  import Offline from './pages/Offline.svelte';
  import Liked from './pages/Liked.svelte';
  import People from './pages/People.svelte';
  import Person from './pages/Person.svelte';
  import Inbox from './pages/Inbox.svelte';
  import Faces from './pages/Faces.svelte';
  import Tasks from './pages/Tasks.svelte';
  import Events from './pages/Events.svelte';
  import Event from './pages/Event.svelte';
  import { session, loadSession } from './lib/session.svelte.js';
  import { route } from './lib/router.svelte.js';
  import { player, setDock } from './lib/player.svelte.js';
  import { loadLibraryInfo } from './lib/store.svelte.js';
  import { connectLive } from './lib/live.svelte.js';

  const publicPage = $derived.by(() => {
    const p = route.path;
    let m;
    if ((m = p.match(/^\/g\/([\w-]+)$/))) return { C: Guest, props: { token: m[1] } };
    if ((m = p.match(/^\/join\/([\w-]+)$/))) return { C: Join, props: { token: m[1] } };
    if ((m = p.match(/^\/setup\/([\w-]+)$/))) return { C: Join, props: { token: m[1], mode: 'setup' } };
    return null;
  });

  const page = $derived.by(() => {
    const p = route.path;
    if (p === '/admin') return { C: Admin };
    if (p === '/upload') return { C: Upload };
    if (p === '/inbox') return { C: Inbox };
    if (p === '/faces') return { C: Faces };
    if (p === '/tasks') return { C: Tasks };
    if (p === '/events') return { C: Events };
    const ev = p.match(/^\/event\/([^/]+)$/);
    if (ev) return { C: Event, props: { id: decodeURIComponent(ev[1]) } };
    if (p === '/offline') return { C: Offline };
    if (p === '/liked') return { C: Liked };
    if (p === '/people') return { C: People };
    const pe = p.match(/^\/person\/([^/]+)$/);
    if (pe) return { C: Person, props: { name: decodeURIComponent(pe[1]) } };
    const pl = p.match(/^\/playlist\/([^/]+)$/);
    if (pl) return { C: Playlist, props: { id: decodeURIComponent(pl[1]) } };
    const e = p.match(/^\/edit\/([^/]+)$/);
    if (e) return { C: Edit, props: { id: decodeURIComponent(e[1]) } };
    if (p === '/') return { C: Home };
    if (p === '/results') return { C: Results };
    if (import.meta.env.DEV && p === '/styleguide') return { C: Styleguide };
    const m = p.match(/^\/watch\/([^/]+)$/);
    if (m) return { C: Watch, props: { id: decodeURIComponent(m[1]) } };
    return { C: NotFound };
  });

  // A page starts fresh for another video, person or playlist, so an error or
  // a slow answer for the last one can't show on the new one. Watch keeps
  // its player across videos, and handles a new id itself.
  const pageKey = $derived(page.C === Watch ? 'watch' : route.path);

  let width = $state(innerWidth);
  let expanded = $state(true);
  let drawer = $state(false);
  const isWatch = $derived(route.path.startsWith('/watch/'));
  const docked = $derived(!isWatch && width >= 792);
  const sidebar = $derived(!docked ? null : width >= 1313 && expanded ? 'full' : 'rail');

  function menu() {
    if (docked && width >= 1313) expanded = !expanded;
    else drawer = !drawer;
  }

  $effect(() => { route.path; route.search; drawer = false; });

  let dock = $state();
  $effect(() => setDock(dock));
  loadSession();
  $effect(() => { if (session.user) loadLibraryInfo(); });
  $effect(() => { if (session.user) return connectLive(); });
</script>

<svelte:window bind:innerWidth={width} onkeydown={(e) => e.key === 'Escape' && (drawer = false)} />

{#if publicPage}
  {#key route.path}<publicPage.C {...publicPage.props} />{/key}
{:else if !session.loaded}
  <!-- checking the session; keep the screen calm -->
{:else if !session.user}
  {#if session.needsSetup}
    <div class="setup-hint">
      <h1>Almost there</h1>
      <p>Open the setup link printed in the MiTube server log to create the admin account.</p>
    </div>
  {:else}
    <Login />
  {/if}
{:else}
  <TopBar onmenu={menu} />
  <div class="shell">
    {#if sidebar}<Sidebar variant={sidebar} />{/if}
    <main class:above-mini={player.video && player.mode === 'mini'}>{#key pageKey}<page.C {...page.props} />{/key}</main>
  </div>
  <Trays />

  {#if drawer}
    <button class="scrim" type="button" aria-label="Close menu" onclick={() => (drawer = false)}></button>
    <Sidebar variant="drawer" onclose={() => (drawer = false)} />
  {/if}
{/if}

<div class="mini-dock" bind:this={dock}></div>
<Toast />
<ConfirmDialog />

<style>
  .setup-hint { max-width: 480px; margin: 20vh auto; padding: 0 var(--sp-4); text-align: center; }
  .setup-hint h1 { font-size: var(--fs-xl); margin-bottom: var(--sp-3); }
  .setup-hint p { color: var(--text-2); }
  .shell { display: flex; align-items: flex-start; }
  main { flex: 1; min-width: 0; }
  .scrim { position: fixed; inset: 0; z-index: 150; border: 0; background: var(--scrim); animation: fade 200ms; }
  @keyframes fade { from { opacity: 0; } }
  .mini-dock {
    position: fixed; right: calc(var(--sp-4) + var(--safe-right)); bottom: calc(var(--sp-4) + var(--safe-bottom)); z-index: 100; width: 400px;
  }
  .mini-dock:empty { display: none; }
  @media (max-width: 655px) {
    .mini-dock {
      left: 0; right: 0; bottom: 0; width: auto;
      padding: 0 var(--safe-right) var(--safe-bottom) var(--safe-left); background: var(--bg);
    }
    /* The mini-player covers the foot of the screen: room for the page's end to scroll above it. */
    main.above-mini { padding-bottom: calc(72px + var(--safe-bottom)); }
  }
</style>
