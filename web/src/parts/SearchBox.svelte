<script>
  import Icon from '../ui/Icon.svelte';
  import { route, query, navigate } from '../lib/router.svelte.js';

  let { autofocus = false, onsubmit } = $props();
  let input = $state();
  let value = $state('');

  $effect(() => { value = route.path === '/results' ? query().get('q') ?? '' : ''; });
  $effect(() => { if (autofocus) input?.focus(); });

  function submit(e) {
    e.preventDefault();
    // A new search keeps the filters already chosen; an empty one lists them all.
    const params = route.path === '/results' ? query() : new URLSearchParams();
    const q = value.trim();
    if (q) params.set('q', q);
    else params.delete('q');
    input.blur();
    navigate(`/results?${params}`);
    onsubmit?.();
  }

  function onKey(e) {
    if (e.key === '/' && !e.target.closest('input, textarea, select')) {
      e.preventDefault();
      input?.focus();
    }
  }
</script>

<svelte:window onkeydown={onKey} />

<form class="search" role="search" onsubmit={submit}>
  <div class="field">
    <input bind:this={input} bind:value type="search" placeholder="Search memories" aria-label="Search"
      enterkeyhint="search" onkeydown={(e) => e.key === 'Escape' && input.blur()} />
  </div>
  <button type="submit" aria-label="Search" title="Search"><Icon name="search" /></button>
</form>

<style>
  .search { display: flex; flex: 1; max-width: 640px; height: 40px; }
  .field {
    flex: 1; display: flex; align-items: center;
    border: 1px solid var(--border-strong); border-right: 0; border-radius: var(--r-pill) 0 0 var(--r-pill);
    padding: 0 var(--sp-4); background: var(--bg);
  }
  .field:focus-within { border-color: var(--focus); box-shadow: inset 0 1px 2px rgb(0 0 0 / 0.2); }
  input { flex: 1; width: 100%; border: 0; outline: 0; background: transparent; font-size: var(--fs-md); }
  input::-webkit-search-cancel-button { cursor: pointer; }
  button {
    width: 64px; display: grid; place-items: center; cursor: pointer;
    border: 1px solid var(--border-strong); border-radius: 0 var(--r-pill) var(--r-pill) 0;
    background: var(--surface);
  }
  button:hover { background: var(--surface-hover); }
</style>
