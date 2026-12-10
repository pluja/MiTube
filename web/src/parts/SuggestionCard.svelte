<!--
  One AI suggestion waiting for review: the video's title and description
  now and as suggested, and the tags it would add. onaccept(suggestion,
  edits) takes it, with what the reviewer wrote instead if they edited it,
  and answers whether that worked; onreject(suggestion) throws it away and
  answers the same. The thumbnail opens the video here, to check the
  suggestion against it.
-->
<script>
  import Thumbnail from '../ui/Thumbnail.svelte';
  import Button from '../ui/Button.svelte';
  import Badge from '../ui/Badge.svelte';
  import TextField from '../ui/TextField.svelte';
  import TagInput from '../ui/TagInput.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import { videoSrc } from '../lib/api.js';
  import { store } from '../lib/store.svelte.js';
  import { relTime } from '../lib/format.js';
  import { changedText, editsFor } from '../lib/suggestions.js';

  let { suggestion, busy = false, onaccept, onreject } = $props();
  const video = $derived(suggestion.video);
  const changed = $derived(changedText(suggestion.changed));
  const tags = $derived(store.facets.tags.map((t) => t.value));

  let form = $state(null); // { title, description, tags } while editing
  // Closed with the dialog's close(), which hands focus back to the thumbnail.
  let watching = $state(false);

  function edit() {
    watching = false;
    form = { title: suggestion.title, description: suggestion.description, tags: [...suggestion.tags] };
  }
  async function accept() {
    if (await onaccept(suggestion)) watching = false;
  }
  async function reject() {
    if (await onreject(suggestion)) watching = false;
  }
  async function save() {
    if (await onaccept(suggestion, editsFor(suggestion, form))) form = null;
  }
</script>

<li class="item">
  <button class="thumb" type="button" onclick={() => (watching = true)} aria-label="Watch {video.title} here"><Thumbnail {video} /></button>
  <div class="body">
    <h3>{video.title}</h3>
    <p class="meta">AI · {suggestion.model} · {relTime(suggestion.at)}</p>
    {#if changed}<p class="changed"><Badge tone="warn">Changed since</Badge> {changed} Edit it to make it yours, or reject it.</p>{/if}

    {#if form}
      <div class="form">
        {#if suggestion.title}
          <TextField label="Title" bind:value={form.title} maxlength="200" hint="Leave it empty to keep “{video.title}”." />
        {/if}
        {#if suggestion.description}
          <TextField label="Description" bind:value={form.description} multiline maxlength="10000"
            hint="Leave it empty to keep the description it has." />
        {/if}
        <TagInput label="Tags to add" bind:values={form.tags} suggestions={tags} prefix="#" placeholder="Add a tag, press Enter" />
      </div>
      <div class="actions">
        <Button variant="filled" disabled={busy} onclick={save}>Save</Button>
        <Button variant="ghost" disabled={busy} onclick={() => (form = null)}>Cancel</Button>
      </div>
    {:else}
      {@render proposal()}
      <div class="actions">{@render choices()}</div>
    {/if}
  </div>

  <Dialog bind:open={watching} title={video.title} size="wide">
    <!-- svelte-ignore a11y_media_has_caption -->
    <video src={videoSrc(video.id, { web: video.web })} controls autoplay playsinline preload="metadata"></video>
    {#if changed}<p class="changed"><Badge tone="warn">Changed since</Badge> {changed} Edit it to make it yours, or reject it.</p>{/if}
    {@render proposal()}
    {#snippet actions()}{@render choices()}{/snippet}
  </Dialog>
</li>

{#snippet proposal()}
  <dl>
    {#if suggestion.title}
      <dt>Title</dt>
      <dd><span class="now">Now: {video.title}</span><span class="new">{suggestion.title}</span></dd>
    {/if}
    {#if suggestion.description}
      <dt>Description</dt>
      <dd><span class="now">Now: {video.description || 'none'}</span><span class="new">{suggestion.description}</span></dd>
    {/if}
    {#if suggestion.tags.length}
      <dt>Tags to add</dt>
      <dd class="tags">{#each suggestion.tags as tag (tag)}<Badge>#{tag}</Badge>{/each}</dd>
    {/if}
  </dl>
{/snippet}

{#snippet choices()}
  <Button variant="filled" icon="check" disabled={busy || !!changed} label="Accept the suggestion for {video.title}"
    onclick={accept}>Accept</Button>
  <Button icon="edit" disabled={busy} label="Edit the suggestion for {video.title}" onclick={edit}>Edit</Button>
  <Button variant="ghost" icon="close" disabled={busy} label="Reject the suggestion for {video.title}"
    onclick={reject}>Reject</Button>
{/snippet}

<style>
  .item { display: grid; grid-template-columns: 200px minmax(0, 1fr); gap: var(--sp-4); padding: var(--sp-4) 0; border-bottom: 1px solid var(--border); }
  .item:last-child { border-bottom: 0; }
  .thumb { align-self: start; padding: 0; border: 0; background: none; cursor: pointer; }
  .body { display: flex; flex-direction: column; gap: var(--sp-2); min-width: 0; }
  h3 { font-size: var(--fs-md); font-weight: var(--fw-bold); overflow-wrap: anywhere; }
  .meta { color: var(--text-2); font-size: var(--fs-xs); }
  .changed { font-size: var(--fs-sm); }
  dl { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: var(--sp-2) var(--sp-4); margin: 0; font-size: var(--fs-sm); }
  dt { color: var(--text-2); }
  dd { margin: 0; display: flex; flex-direction: column; gap: 2px; overflow-wrap: anywhere; }
  .now { color: var(--text-2); }
  .new { font-weight: var(--fw-medium); white-space: pre-line; }
  .tags { flex-direction: row; flex-wrap: wrap; gap: var(--sp-1); }
  .form { display: flex; flex-direction: column; gap: var(--sp-3); }
  video { width: 100%; max-height: 60dvh; border-radius: var(--r-sm); background: #000; }
  .actions { display: flex; flex-wrap: wrap; gap: var(--sp-2); margin-top: var(--sp-1); }
  @media (max-width: 655px) {
    .item { grid-template-columns: 1fr; }
    dl { grid-template-columns: 1fr; }
  }
</style>
