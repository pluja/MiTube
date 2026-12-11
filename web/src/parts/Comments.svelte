<script>
  import Avatar from '../ui/Avatar.svelte';
  import Button from '../ui/Button.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Icon from '../ui/Icon.svelte';
  import TimeText from '../ui/TimeText.svelte';
  import CommentComposer from './CommentComposer.svelte';
  import { api } from '../lib/api.js';
  import { session, isAdmin } from '../lib/session.svelte.js';
  import { seekTo } from '../lib/player.svelte.js';
  import { plural, relTime } from '../lib/format.js';
  import { personOf } from '../lib/people.js';
  import { personUrl } from '../lib/router.svelte.js';
  import { showToast } from '../lib/toast.svelte.js';
  import { confirmDialog } from '../lib/confirm.svelte.js';

  // count: how many the video's details say there are, shown until they're in.
  let { videoId, count = 0 } = $props();

  let comments = $state(null); // null while loading
  let error = $state('');
  let replyTo = $state(null);
  let editing = $state(null);
  let expanded = $state({});

  function load(id) {
    comments = null;
    error = '';
    api.comments(id).then(
      (c) => { if (id === videoId) comments = c; },
      (e) => { if (id === videoId) error = e.message; },
    );
  }
  $effect(() => load(videoId));

  const top = $derived((comments ?? []).filter((c) => !c.parent).toReversed());
  const repliesOf = (id) => comments.filter((c) => c.parent === id);

  async function add(text, parent) {
    try {
      const c = await api.addComment(videoId, text, parent);
      comments = [...(comments ?? []), c];
      if (parent) { replyTo = null; expanded[parent] = true; }
    } catch (e) { showToast(e.message); throw e; }
  }

  async function edit(c, text) {
    try {
      const updated = await api.editComment(videoId, c.id, text);
      comments = comments.map((x) => (x.id === c.id ? updated : x));
      editing = null;
    } catch (e) { showToast(e.message); throw e; }
  }

  async function remove(c) {
    const question = { title: 'Delete this comment?', message: c.parent ? '' : 'Replies to it will be deleted too.', confirmLabel: 'Delete', danger: true };
    if (!(await confirmDialog(question))) return;
    try {
      await api.deleteComment(videoId, c.id);
      comments = comments.filter((x) => x.id !== c.id && x.parent !== c.id);
    } catch (e) { showToast(e.message); }
  }
</script>

{#snippet comment(c, reply)}
  <div class="comment" class:reply>
    <Avatar name={c.author} accountId={c.authorId} size={reply ? 24 : 40} />
    <div class="body">
      {#if editing === c.id}
        <CommentComposer initial={c.text} submitLabel="Save" small autofocus
          onsubmit={(t) => edit(c, t)} oncancel={() => (editing = null)} />
      {:else}
        {@const who = personOf(c.author, c.authorId)}
        <p class="head">{#if who}<a href={personUrl(who.name)}><b>{c.author}</b></a>{:else}<b>{c.author}</b>{/if} <span>{relTime(c.created)}{c.edited ? ' (edited)' : ''}</span></p>
        <p class="text"><TimeText text={c.text} onseek={seekTo} /></p>
        <div class="actions">
          <Button variant="ghost" size="sm" onclick={() => (replyTo = reply ? c.parent : c.id)}>Reply</Button>
          {#if c.authorId === session.user?.id}
            <Button variant="ghost" size="sm" icon="edit" label="Edit" onclick={() => (editing = c.id)} />
          {/if}
          {#if c.authorId === session.user?.id || isAdmin()}
            <Button variant="ghost" size="sm" icon="delete" label="Delete" onclick={() => remove(c)} />
          {/if}
        </div>
      {/if}
    </div>
  </div>
{/snippet}

<section class="comments" aria-label="Comments">
  <h2>{plural(comments?.length ?? count, 'Comment')}</h2>
  <CommentComposer onsubmit={(t) => add(t)} />
  {#if error && !session.offline}
    <EmptyState icon="warning" title="Couldn't load the comments">{error} <Button onclick={() => load(videoId)}>Try again</Button></EmptyState>
  {/if}

  {#each top as c (c.id)}
    {@const replies = repliesOf(c.id)}
    <div class="thread">
      {@render comment(c, false)}
      <div class="replies">
        {#if replies.length}
          <button class="toggle" type="button" onclick={() => (expanded[c.id] = !expanded[c.id])}>
            <Icon name={expanded[c.id] ? 'chevron-up' : 'chevron-down'} size={20} />
            {expanded[c.id] ? `Hide ${replies.length === 1 ? 'reply' : 'replies'}` : plural(replies.length, 'reply', 'replies')}
          </button>
          {#if expanded[c.id]}
            {#each replies as r (r.id)}{@render comment(r, true)}{/each}
          {/if}
        {/if}
        {#if replyTo === c.id}
          <CommentComposer placeholder="Add a reply…" submitLabel="Reply" small autofocus
            onsubmit={(t) => add(t, c.id)} oncancel={() => (replyTo = null)} />
        {/if}
      </div>
    </div>
  {/each}
</section>

<style>
  .comments { display: flex; flex-direction: column; gap: var(--sp-5); margin-top: var(--sp-5); }
  h2 { font-size: var(--fs-lg); font-weight: 700; }
  .comment { display: flex; gap: var(--sp-4); }
  .comment.reply { gap: var(--sp-3); }
  .body { flex: 1; min-width: 0; }
  .head { font-size: var(--fs-xs); margin-bottom: 2px; }
  .head b { font-weight: var(--fw-medium); }
  .head span { color: var(--text-2); }
  .text { white-space: pre-wrap; overflow-wrap: anywhere; font-size: var(--fs-sm); }
  .actions { display: flex; gap: var(--sp-1); margin: 2px 0 0 -12px; }
  .replies { margin-left: 56px; display: flex; flex-direction: column; gap: var(--sp-3); }
  .replies:empty { display: none; }
  .thread { display: flex; flex-direction: column; gap: var(--sp-2); }
  .toggle {
    display: inline-flex; align-items: center; gap: var(--sp-2); align-self: flex-start; height: 36px; padding: 0 var(--sp-4);
    margin-left: -16px; border: 0; border-radius: var(--r-pill); background: none; cursor: pointer;
    color: var(--focus); font-weight: var(--fw-medium);
  }
  .toggle:hover { background: color-mix(in srgb, var(--focus) 12%, transparent); }
</style>
