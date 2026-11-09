<script>
  import Avatar from '../ui/Avatar.svelte';
  import Badge from '../ui/Badge.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import Icon from '../ui/Icon.svelte';
  import SelectField from '../ui/SelectField.svelte';
  import TextField from '../ui/TextField.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import { api } from '../lib/api.js';
  import { session, isAdmin } from '../lib/session.svelte.js';
  import { watchUrl } from '../lib/router.svelte.js';
  import { relTime, fullDate } from '../lib/format.js';
  import { copy } from '../lib/clipboard.js';
  import { showToast } from '../lib/toast.svelte.js';

  let users = $state([]);
  let invites = $state([]);
  let links = $state([]);
  let showRevoked = $state(false);

  // "Invite" dialog
  let inviteOpen = $state(false);
  let inviteRole = $state('family');
  let created = $state(null); // { url, title, text }

  async function load() {
    [users, invites, links] = await Promise.all([api.users(), api.invites(), api.guestLinks()]);
  }
  $effect(() => {
    document.title = 'Family & sharing - MiTube';
    if (isAdmin()) load();
  });

  const pending = $derived(invites.filter((i) => !i.usedBy && new Date(i.expires) > new Date()));
  const visibleLinks = $derived(showRevoked ? links : links.filter((l) => l.active));
  const inactiveCount = $derived(links.filter((l) => !l.active).length);

  async function createInvite() {
    const r = await api.createInvite(inviteRole);
    inviteOpen = false;
    created = { url: `${location.origin}/join/${r.token}`, title: 'Invite link ready',
      text: `Send this to the person you're inviting. It works once and expires ${relTime(r.invite.expires)}.` };
    load();
  }

  async function resetPassword(u) {
    const r = await api.createInvite(u.role, u.id);
    created = { url: `${location.origin}/join/${r.token}`, title: `Password reset for ${u.name}`,
      text: `Send this to ${u.name}. They can choose a new password once; it expires ${relTime(r.invite.expires)}.` };
    load();
  }

  async function removeUser(u) {
    if (!confirm(`Remove ${u.name}? They'll be signed out everywhere. Their comments stay.`)) return;
    try { await api.removeUser(u.id); load(); } catch (e) { showToast(e.message); }
  }

  async function revokeInvite(i) {
    await api.revokeInvite(i.id);
    load();
  }

  async function revokeLink(l) {
    if (!confirm(`Switch off this link${l.label ? ` for ${l.label}` : ''}? Anyone using it loses access immediately.`)) return;
    await api.revokeGuestLink(l.id);
    showToast('Link switched off');
    load();
  }

  function linkStatus(l) {
    if (l.revoked) return { tone: 'bad', text: 'Switched off' };
    if (!l.active) return { tone: 'neutral', text: 'Expired' };
    return { tone: 'good', text: `Expires ${relTime(l.expires)}` };
  }
</script>

{#if !isAdmin()}
  <EmptyState icon="lock" title="Only admins can manage the family" />
{:else}
  <div class="admin">
    <h1>Family &amp; sharing</h1>

    <section>
      <header>
        <div><h2>Family members</h2><p>People who can sign in, watch everything, comment and like.</p></div>
        <Button variant="filled" icon="person-add" onclick={() => (inviteOpen = true)}>Invite</Button>
      </header>
      <ul class="list">
        {#each users as u (u.id)}
          <li>
            <Avatar name={u.name} size={40} />
            <div class="grow">
              <div class="name">{u.name} {#if u.id === session.user.id}<span class="muted">(you)</span>{/if}</div>
              <div class="muted">Joined {fullDate(u.created.slice(0, 10))}</div>
            </div>
            <Badge tone={u.role === 'admin' ? 'warn' : 'neutral'}>{u.role === 'admin' ? 'Admin' : 'Family'}</Badge>
            {#if u.id !== session.user.id}
              <Button variant="ghost" icon="key" label="Reset password" onclick={() => resetPassword(u)} />
              <Button variant="ghost" icon="delete" label="Remove" onclick={() => removeUser(u)} />
            {/if}
          </li>
        {/each}
      </ul>

      {#if pending.length}
        <h3>Pending invites</h3>
        <ul class="list">
          {#each pending as i (i.id)}
            <li>
              <span class="icon"><Icon name={i.resetFor ? 'key' : 'link'} /></span>
              <div class="grow">
                <div class="name">{i.resetFor ? `Password reset for ${i.resetFor}` : `Invite as ${i.role === 'admin' ? 'admin' : 'family'}`}</div>
                <div class="muted">Created by {i.createdBy} · expires {relTime(i.expires)}</div>
              </div>
              <Button variant="ghost" icon="close" label="Cancel invite" onclick={() => revokeInvite(i)} />
            </li>
          {/each}
        </ul>
      {/if}
    </section>

    <section>
      <header>
        <div>
          <h2>Guest links</h2>
          <p>Share a single video with someone outside the family. Create one from the <b>Share</b> button on any video.</p>
        </div>
      </header>
      {#if visibleLinks.length === 0}
        <p class="muted empty">{links.length ? 'No active guest links.' : 'No guest links yet.'}</p>
      {:else}
        <ul class="list">
          {#each visibleLinks as l (l.id)}
            {@const st = linkStatus(l)}
            <li class:inactive={!l.active}>
              <span class="icon"><Icon name={l.hasPin ? 'lock' : 'link'} /></span>
              <div class="grow">
                <div class="name"><a href={watchUrl(l.videoId)}>{l.videoTitle}</a>{#if l.label}<span class="muted"> · for {l.label}</span>{/if}</div>
                <div class="muted">
                  {l.hasPin ? 'PIN protected' : 'No PIN'}{l.allowDownload ? ' · downloads allowed' : ''}
                  · opened {l.views} {l.views === 1 ? 'time' : 'times'}{l.lastUsed ? `, last ${relTime(l.lastUsed)}` : ''}
                  · by {l.createdBy}
                </div>
              </div>
              <Badge tone={st.tone}>{st.text}</Badge>
              {#if l.active}<Button variant="ghost" icon="close" label="Switch off" onclick={() => revokeLink(l)} />{/if}
            </li>
          {/each}
        </ul>
      {/if}
      {#if inactiveCount}
        <Button variant="ghost" size="sm" onclick={() => (showRevoked = !showRevoked)}>
          {showRevoked ? 'Hide' : 'Show'} {inactiveCount} expired or switched-off {inactiveCount === 1 ? 'link' : 'links'}
        </Button>
      {/if}
    </section>
  </div>

  <Dialog bind:open={inviteOpen} title="Invite someone">
    <p class="muted">You'll get a link to send them. It works once and expires in 7 days.</p>
    <SelectField label="They can" bind:value={inviteRole} options={[
      { value: 'family', label: 'Watch, comment and like (family)' },
      { value: 'admin', label: 'Also invite people and share links (admin)' },
    ]} />
    {#snippet actions()}
      <Button variant="ghost" onclick={() => (inviteOpen = false)}>Cancel</Button>
      <Button variant="filled" icon="link" onclick={createInvite}>Create invite link</Button>
    {/snippet}
  </Dialog>

  <Dialog open={!!created} title={created?.title} onclose={() => (created = null)}>
    <p class="muted">{created?.text}</p>
    <TextField label="Link" value={created?.url} readonly onfocus={(e) => e.target.select()} />
    {#snippet actions()}
      <Button variant="ghost" onclick={() => (created = null)}>Done</Button>
      <Button variant="filled" icon="copy" onclick={() => copy(created.url, 'Link copied')}>Copy link</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .admin { max-width: 880px; margin: 0 auto; padding: var(--sp-5) var(--gutter) var(--sp-6); }
  h1 { font-size: 28px; margin-bottom: var(--sp-5); }
  section { padding: var(--sp-5) 0; border-top: 1px solid var(--border); }
  header { display: flex; justify-content: space-between; align-items: flex-start; gap: var(--sp-4); margin-bottom: var(--sp-4); }
  h2 { font-size: var(--fs-lg); }
  h3 { font-size: var(--fs-md); margin: var(--sp-5) 0 var(--sp-2); }
  header p { color: var(--text-2); margin-top: var(--sp-1); }
  .list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; }
  li { display: flex; align-items: center; gap: var(--sp-3); padding: var(--sp-3) 0; border-bottom: 1px solid var(--border); }
  li:last-child { border-bottom: 0; }
  li.inactive { opacity: 0.6; }
  .grow { flex: 1; min-width: 0; }
  .name { font-weight: var(--fw-medium); overflow-wrap: anywhere; }
  .name a:hover { text-decoration: underline; }
  .muted { color: var(--text-2); font-size: var(--fs-xs); font-weight: 400; }
  .icon { display: grid; place-items: center; width: 40px; height: 40px; border-radius: 50%; background: var(--surface); flex: none; }
  .empty { padding: var(--sp-3) 0; }
  @media (max-width: 655px) {
    header { flex-direction: column; }
    li { flex-wrap: wrap; }
    li :global(.badge) { order: 3; margin-left: 52px; }
  }
</style>
