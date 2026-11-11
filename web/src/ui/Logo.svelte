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
    <rect width="32" height="32" rx="7" fill="url(#{id}-g)" />
    <path d="M16 6.5 25.75 14.5V24.5H6.25V14.5Z" fill="#fff" stroke="#fff" stroke-width="2.25" stroke-linejoin="round" />
    <path d="M13.9 15.25v6.25l5.4-3.1Z" fill="var(--brand)" stroke="var(--brand)" stroke-width="1.4" stroke-linejoin="round" />
  </svg>
  <span class="word">MiTube</span>
</svelte:element>

<style>
  .logo { display: inline-flex; align-items: center; gap: 6px; padding: 0 var(--sp-2); }
  .word { font-size: 19px; font-weight: 700; letter-spacing: -0.6px; }
</style>
