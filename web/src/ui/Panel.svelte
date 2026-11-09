<!-- Centered card used for sign-in, join, setup and the guest PIN screen. -->
<script>
  import Logo from './Logo.svelte';
  let { title, subtitle = '', children } = $props();
</script>

<div class="screen">
  <div class="panel">
    <Logo href={null} />
    <h1>{title}</h1>
    {#if subtitle}<p class="sub">{subtitle}</p>{/if}
    {@render children?.()}
  </div>
</div>

<style>
  .screen { min-height: 100dvh; display: grid; place-items: center; padding: var(--sp-4); }
  .panel {
    width: min(420px, 100%); display: flex; flex-direction: column; gap: var(--sp-4);
    padding: var(--sp-6) var(--sp-5); border: 1px solid var(--border); border-radius: var(--r-md); background: var(--bg);
  }
  .panel > :global(.logo) { align-self: center; margin-bottom: var(--sp-2); }
  h1 { font-size: var(--fs-xl); text-align: center; }
  .panel :global(form) { display: flex; flex-direction: column; gap: var(--sp-4); }
  .sub { color: var(--text-2); text-align: center; margin-top: calc(var(--sp-2) * -1); }
  @media (max-width: 480px) { .panel { border: 0; padding: var(--sp-4) 0; } }
</style>
