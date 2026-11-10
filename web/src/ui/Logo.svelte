<script>
  let { href = '/' } = $props();
  const id = $props.id();
</script>

<svelte:element this={href ? 'a' : 'span'} {href} class="logo" aria-label={href ? 'MiTube home' : 'MiTube'}>
  <svg viewBox="0 0 32 32" width="30" height="30" aria-hidden="true">
    <defs>
      <linearGradient id="{id}-g" x1="0" y1="0" x2="1" y2="1">
        <stop offset="0" stop-color="var(--brand-2)" /><stop offset="1" stop-color="var(--brand)" />
      </linearGradient>
    </defs>
    <circle cx="16" cy="16" r="15" fill="url(#{id}-g)" />
    <path d="M13 10.5v11l8.5-5.5z" fill="#fff" />
  </svg>
  <span class="word">MiTube</span>
</svelte:element>

<style>
  .logo { display: inline-flex; align-items: center; gap: 6px; padding: 0 var(--sp-2); }
  .word { font-size: 19px; font-weight: 700; letter-spacing: -0.6px; }
</style>
