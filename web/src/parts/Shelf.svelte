<!--
  A titled section of the home page.
  variant: row (scrolls sideways) | plain
  more: { href, label }, a link to all of it.
  Omit title while it loads: a placeholder stands in.
-->
<script>
  let { title, hint, more, variant = 'row', children } = $props();
</script>

<section class="shelf" aria-label={title}>
  <header>
    <div>
      {#if title == null}<div class="skeleton heading"></div>{:else}<h2>{title}</h2>{/if}
      {#if hint}<p>{hint}</p>{/if}
    </div>
    {#if more}<a href={more.href}>{more.label}</a>{/if}
  </header>
  <div class={variant}>{@render children()}</div>
</section>

<style>
  .shelf { margin-bottom: var(--sp-6); padding-bottom: var(--sp-5); border-bottom: 1px solid var(--border); }
  header { display: flex; align-items: baseline; justify-content: space-between; gap: var(--sp-3); margin-bottom: var(--sp-4); }
  h2 { font-size: var(--fs-lg); }
  .heading { width: min(280px, 60vw); height: 1.4em; font-size: var(--fs-lg); }
  p { margin-top: 2px; color: var(--text-2); font-size: var(--fs-sm); }
  a { flex: none; color: var(--focus); font-weight: var(--fw-medium); }
  a:hover { text-decoration: underline; }
  .row {
    display: grid; grid-auto-flow: column; grid-auto-columns: var(--item, minmax(260px, calc((100% - 3 * var(--sp-4)) / 4)));
    gap: var(--sp-4); overflow-x: auto; scrollbar-width: thin; padding-bottom: var(--sp-2);
  }
  @media (max-width: 655px) { .row { grid-auto-columns: var(--item-phone, 75%); } }
</style>
