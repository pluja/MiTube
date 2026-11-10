<!--
  A face to keep or leave out with one click. Clicking an excluded tile brings
  it back. href: where the face can be seen in its video (opens a new tab).
-->
<script>
  import Icon from './Icon.svelte';

  let { src, caption = '', title = '', selected = true, href, onclick } = $props();
</script>

<div class="tile" class:out={!selected}>
  <button type="button" aria-pressed={selected} {title} {onclick}>
    <img {src} alt={title} loading="lazy" width="160" height="160" />
    <span class="mark" aria-hidden="true"><Icon name={selected ? 'check' : 'close'} size={16} /></span>
  </button>
  {#if caption || href}
    <div class="caption">
      <span>{caption}</span>
      {#if href}<a {href} target="_blank" rel="noopener" title="See it in the video" aria-label="See it in the video"><Icon name="play" size={16} /></a>{/if}
    </div>
  {/if}
</div>

<style>
  .tile { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  button {
    position: relative; display: block; width: 100%; aspect-ratio: 1; padding: 0; border: 0; cursor: pointer;
    border-radius: var(--r-md); overflow: hidden; background: var(--surface);
    outline: 3px solid var(--focus); outline-offset: -3px;
    transition: outline-color var(--dur), opacity var(--dur);
  }
  img { display: block; width: 100%; height: 100%; object-fit: cover; }
  .mark {
    position: absolute; top: 6px; right: 6px; display: grid; place-items: center;
    width: 22px; height: 22px; border-radius: 50%; background: var(--focus); color: #fff;
  }
  .out button { outline-color: transparent; opacity: 0.4; }
  .out .mark { background: var(--badge-bg); }
  button:hover { opacity: 0.9; }
  .out button:hover { opacity: 0.6; }
  .caption { display: flex; align-items: center; gap: 2px; min-height: 24px; color: var(--text-2); font-size: var(--fs-xs); }
  .caption span { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .caption a { display: grid; place-items: center; width: 24px; height: 24px; border-radius: 50%; color: var(--text-2); }
  .caption a:hover { background: var(--surface); color: var(--text); }
</style>
