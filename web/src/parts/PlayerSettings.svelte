<script>
  import Icon from '../ui/Icon.svelte';

  let {
    speed = $bindable(), speeds,
    quality = $bindable(), qualities = [],
    captionsOn = $bindable(), language = '',
    onclose,
  } = $props();

  let panel = $state('main');
  let menu = $state();

  const speedLabel = (s) => (s === 1 ? 'Normal' : `${s}×`);
  const qualityLabel = $derived(qualities.find((q) => q.id === quality)?.label ?? '');
  const captionOptions = $derived([{ id: false, label: 'Off' }, { id: true, label: language }]);

  const panels = $derived({
    speed: { title: 'Playback speed', options: speeds.map((s) => ({ id: s, label: speedLabel(s) })), current: speed, choose: (id) => (speed = id) },
    quality: { title: 'Quality', options: qualities, current: quality, choose: (id) => (quality = id) },
    captions: { title: 'Subtitles', options: captionOptions, current: captionsOn, choose: (id) => (captionsOn = id) },
  });

  const items = () => [...menu.querySelectorAll('button')];

  // Moves focus to the panel's first button (or its selected one) whenever it changes.
  $effect(() => {
    panel;
    queueMicrotask(() => (menu?.querySelector('[aria-checked="true"]') ?? items()[0])?.focus());
  });

  function key(event) {
    if (event.key === 'Escape') {
      event.stopPropagation();
      if (panel === 'main') onclose();
      else panel = 'main';
    } else if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault();
      event.stopPropagation(); // not the player's volume keys
      const all = items();
      const next = all.indexOf(document.activeElement) + (event.key === 'ArrowDown' ? 1 : -1);
      all[(next + all.length) % all.length].focus();
    }
  }

  function choose(option) {
    panels[panel].choose(option.id);
    onclose();
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="menu" bind:this={menu} onkeydown={key} onclick={(e) => e.stopPropagation()} role="presentation">
  {#if panel === 'main'}
    <button type="button" onclick={() => (panel = 'speed')}>
      <Icon name="speed" size={20} /><span>Playback speed</span><em>{speedLabel(speed)}</em><Icon name="chevron-right" size={20} />
    </button>
    {#if qualities.length}
      <button type="button" onclick={() => (panel = 'quality')}>
        <Icon name="quality" size={20} /><span>Quality</span><em>{qualityLabel}</em><Icon name="chevron-right" size={20} />
      </button>
    {/if}
    {#if language}
      <button type="button" onclick={() => (panel = 'captions')}>
        <Icon name="captions" size={20} /><span>Subtitles</span><em>{captionsOn ? language : 'Off'}</em><Icon name="chevron-right" size={20} />
      </button>
    {/if}
  {:else}
    {@const { title, options, current } = panels[panel]}
    <button type="button" class="back" onclick={() => (panel = 'main')}><Icon name="back" size={20} /><span>{title}</span></button>
    {#each options as option (option.id)}
      <button type="button" role="menuitemradio" aria-checked={option.id === current} onclick={() => choose(option)}>
        <span class="tick">{#if option.id === current}<Icon name="check" size={20} />{/if}</span>
        <span>{option.label}</span>
        {#if option.detail}<em>{option.detail}</em>{/if}
      </button>
    {/each}
  {/if}
</div>

<style>
  .menu {
    position: absolute; right: 12px; bottom: 60px; z-index: 3; min-width: 260px; max-width: calc(100% - 24px);
    max-height: calc(100% - 84px); overflow-y: auto; padding: var(--sp-2) 0;
    border-radius: var(--r-md); background: rgb(28 28 28 / 0.95); color: #fff; backdrop-filter: blur(8px);
  }
  button {
    display: flex; align-items: center; gap: var(--sp-3); width: 100%; height: 44px; padding: 0 var(--sp-4);
    border: 0; background: none; color: inherit; cursor: pointer; text-align: left; font-size: var(--fs-sm);
  }
  button:hover, button:focus-visible { background: rgb(255 255 255 / 0.12); outline: none; }
  button span { flex: 1; }
  em { font-style: normal; opacity: 0.75; font-size: var(--fs-xs); }
  .tick { flex: none; width: 20px; }
  .back { border-bottom: 1px solid rgb(255 255 255 / 0.15); margin-bottom: var(--sp-1); font-weight: var(--fw-medium); }
</style>
