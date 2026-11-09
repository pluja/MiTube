<!--
  YouTube-style comments: newest first, one level of replies, edit/delete
  your own (admins can delete any). "2:15" in a comment jumps the video.
-->
<script>
  import Avatar from '../ui/Avatar.svelte';
  import Button from '../ui/Button.svelte';
  import Icon from '../ui/Icon.svelte';
  import CommentComposer from './CommentComposer.svelte';
  import { api } from '../lib/api.js';
  import { session, isAdmin } from '../lib/session.svelte.js';
  import { seekTo } from '../lib/player.svelte.js';
  import { relTime } from '../lib/format.js';
  import { showToast } from '../lib/toast.svelte.js';

  let { videoId, onchange } = $props();

  let comments = $state([]);
  let replyTo = $state(null);
  let editing = $state(null);
  let expanded = $state({});

  $effect(() => {
    const id = videoId;
    comments = [];
    api.comments(id).then((c) => { if (id === videoId) comments = c; });
  });

  $effect(() => onchange?.(comments.length));

  const top = $derived(comments.filter((c) => !c.parent).toReversed());
  const repliesOf = (id) => comments.filter((c) => c.parent === id);

  async function add(text, parent) {
    try {
      const c = await api.addComment(videoId, text, parent);
      comments = [...comments, c];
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
    if (!confirm('Delete this comment?' + (c.parent ? '' : ' Replies to it will be deleted too.'))) return;
    try {
      await api.deleteComment(videoId, c.id);
      comments = comments.filter((x) => x.id !== c.id && x.parent !== c.id);
    } catch (e) { showToast(e.message); }
  }

  // Split text into plain parts and clickable timestamps like 1:05 or 1:02:03.
  const stamp = /\b(?:(\d{1,2}):)?([0-5]?\d):([0-5]\d)\b/g;
  function parts(text) {
    const out = [];
    let last = 0;
    for (const m of text.matchAll(stamp)) {
      out.push({ text: text.slice(last, m.index) });
      out.push({ text: m[0], t: (+(m[1] ?? 0)) * 3600 + +m[2] * 60 + +m[3] });
      last = m.index + m[0].length;
    }
    out.push({ text: text.slice(last) });
    return out;
  }
</script>

{#snippet comment(c, reply)}
  <div class="comment" class:reply>
    <Avatar name={c.author} size={reply ? 24 : 40} />
    <div class="body">
      {#if editing === c.id}
        <CommentComposer initial={c.text} submitLabel="Save" small autofocus
          onsubmit={(t) => edit(c, t)} oncancel={() => (editing = null)} />
      {:else}
        <p class="head"><b>{c.author}</b> <span>{relTime(c.created)}{c.edited ? ' (edited)' : ''}</span></p>
        <p class="text">{#each parts(c.text) as p}{#if p.t != null}<button class="stamp" type="button" onclick={() => seekTo(p.t)}>{p.text}</button>{:else}{p.text}{/if}{/each}</p>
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
  <h2>{comments.length} {comments.length === 1 ? 'Comment' : 'Comments'}</h2>
  <CommentComposer onsubmit={(t) => add(t)} />

  {#each top as c (c.id)}
    {@const replies = repliesOf(c.id)}
    <div class="thread">
      {@render comment(c, false)}
      <div class="replies">
        {#if replies.length}
          <button class="toggle" type="button" onclick={() => (expanded[c.id] = !expanded[c.id])}>
            <Icon name={expanded[c.id] ? 'chevron-up' : 'chevron-down'} size={20} />
            {expanded[c.id] ? 'Hide' : replies.length} {replies.length === 1 ? 'reply' : 'replies'}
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
  .stamp { border: 0; padding: 0; background: none; color: var(--focus); cursor: pointer; font: inherit; }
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
