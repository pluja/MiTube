<script>
  import Page from '../ui/Page.svelte';
  import Avatar from '../ui/Avatar.svelte';
  import Badge from '../ui/Badge.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import SelectField from '../ui/SelectField.svelte';
  import TextField from '../ui/TextField.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import ListRow from '../ui/ListRow.svelte';
  import { api } from '../lib/api.js';
  import { session, isAdmin } from '../lib/session.svelte.js';
  import { watchUrl, playlistUrl } from '../lib/router.svelte.js';
  import { relTime, fullDate, plural } from '../lib/format.js';
  import { copyText } from '../lib/clipboard.js';
  import { showToast, showError } from '../lib/toast.svelte.js';
  import { confirmDialog } from '../lib/confirm.svelte.js';

  let users = $state([]);
  let invites = $state([]);
  let links = $state([]);
  let loaded = $state(false);
  let loadError = $state(''); // the first load's: once there's a page, a toast says it
  let showRevoked = $state(false);

  let inviteOpen = $state(false);
  let inviteRole = $state('family');
  let inviteError = $state('');
  let created = $state(null); // { url, title, text }
  let copied = $state(''); // said in the dialog: a toast would be behind it

  async function load() {
    try {
      [users, invites, links] = await Promise.all([api.users(), api.invites(), api.guestLinks()]);
      [loaded, loadError] = [true, ''];
    } catch (e) {
      if (loaded) showError(e.message);
      else loadError = e.message;
    }
  }

  // Runs a change, then shows the list as it is now; a failure is said, not swallowed.
  async function change(action) {
    try {
      await action();
    } catch (e) {
      showError(e.message);
    }
    await load();
  }
  $effect(() => { if (isAdmin()) load(); });

  const pending = $derived(invites.filter((i) => !i.usedBy && new Date(i.expires) > new Date()));
  const visibleLinks = $derived(showRevoked ? links : links.filter((l) => l.active));
  const inactiveCount = $derived(links.filter((l) => !l.active).length);

  async function createInvite() {
    inviteError = '';
    try {
      const r = await api.createInvite(inviteRole);
      inviteOpen = false;
      showCreated({ url: `${location.origin}/join/${r.token}`, title: 'Invite link ready',
        text: `Send this to the person you're inviting. It works once and expires ${relTime(r.invite.expires)}.` });
      load();
    } catch (e) {
      inviteError = e.message;
    }
  }

  const resetPassword = (u) => change(async () => {
    const r = await api.createInvite(u.role, u.id);
    showCreated({ url: `${location.origin}/join/${r.token}`, title: `Password reset for ${u.name}`,
      text: `Send this to ${u.name}. They can choose a new password once; it expires ${relTime(r.invite.expires)}.` });
  });

  function showCreated(link) {
    copied = '';
    created = link;
  }

  async function copyLink() {
    copied = (await copyText(created.url)) ? 'Link copied' : '';
  }

  async function removeUser(u) {
    const question = { title: `Remove ${u.name}?`, message: "They'll be signed out everywhere. Their comments stay.", confirmLabel: 'Remove', danger: true };
    if (await confirmDialog(question)) change(() => api.removeUser(u.id));
  }

  // Asked first rather than offering Undo: a link waiting out an Undo would
  // still work, and a closed tab would leave it working.
  async function revokeInvite(i) {
    const question = {
      title: i.resetFor ? `Cancel the password reset for ${i.resetFor}?` : 'Cancel this invite?',
      message: 'The link stops working at once. You can make a new one any time.',
      confirmLabel: i.resetFor ? 'Cancel reset' : 'Cancel invite', cancelLabel: 'Keep it', danger: true,
    };
    if (!(await confirmDialog(question))) return;
    change(async () => {
      await api.revokeInvite(i.id);
      showToast(i.resetFor ? `Cancelled the password reset for ${i.resetFor}` : 'Cancelled the invite');
    });
  }

  async function revokeLink(l) {
    const question = { title: `Switch off this link${l.label ? ` for ${l.label}` : ''}?`, message: 'Anyone using it loses access immediately.',
      confirmLabel: 'Switch off', danger: true };
    if (!(await confirmDialog(question))) return;
    change(async () => {
      await api.revokeGuestLink(l.id);
      showToast('Link switched off');
    });
  }

  function linkStatus(l) {
    if (l.revoked) return { tone: 'bad', text: 'Switched off' };
    if (!l.active) return { tone: 'neutral', text: 'Expired' };
    return { tone: 'good', text: `Expires ${relTime(l.expires)}` };
  }
</script>

{#if !isAdmin()}
  <EmptyState icon="lock" title="Only admins can manage the family" />
{:else if loadError}
  <EmptyState icon="warning" title="Couldn't load Family & sharing">{loadError} <Button onclick={load}>Try again</Button></EmptyState>
{:else if loaded}
  <Page title="Family & sharing" width="narrow">

    <section>
      <header>
        <div><h2>Family members</h2><p>People who can sign in, watch everything, comment and like.</p></div>
        <Button variant="filled" icon="person-add" onclick={() => (inviteOpen = true)}>Invite</Button>
      </header>
      <ul class="rows">
        {#each users as u (u.id)}
          <ListRow>
            {#snippet lead()}<Avatar name={u.name} size={40} />{/snippet}
            {#snippet title()}{u.name} {#if u.id === session.user.id}<span class="muted">(you)</span>{/if}{/snippet}
            {#snippet meta()}Joined {fullDate(u.created.slice(0, 10))}{/snippet}
            <Badge tone={u.role === 'admin' ? 'warn' : 'neutral'}>{u.role === 'admin' ? 'Admin' : 'Family'}</Badge>
            {#if u.id !== session.user.id}
              <Button variant="ghost" icon="key" label="Reset password" onclick={() => resetPassword(u)} />
              <Button variant="ghost" icon="delete" label="Remove" onclick={() => removeUser(u)} />
            {/if}
          </ListRow>
        {/each}
      </ul>

      {#if pending.length}
        <h3>Pending invites</h3>
        <ul class="rows">
          {#each pending as i (i.id)}
            <ListRow icon={i.resetFor ? 'key' : 'link'}>
              {#snippet title()}{i.resetFor ? `Password reset for ${i.resetFor}` : `Invite as ${i.role === 'admin' ? 'admin' : 'family'}`}{/snippet}
              {#snippet meta()}Created by {i.createdBy} · expires {relTime(i.expires)}{/snippet}
              <Button variant="ghost" icon="close" label="Cancel invite" onclick={() => revokeInvite(i)} />
            </ListRow>
          {/each}
        </ul>
      {/if}
    </section>

    <section>
      <header>
        <div>
          <h2>Guest links</h2>
          <p>Share a video or a playlist with someone outside the family. Create one from <b>Share</b> on any video, or on a family playlist's page.</p>
        </div>
      </header>
      {#if visibleLinks.length === 0}
        <p class="muted empty">{links.length ? 'No active guest links.' : 'No guest links yet.'}</p>
      {:else}
        <ul class="rows">
          {#each visibleLinks as l (l.id)}
            {@const st = linkStatus(l)}
            <ListRow icon={l.hasPin ? 'lock' : 'link'} dim={!l.active}>
              {#snippet title()}{#if l.playlistId}<span class="muted">Playlist </span>{/if}<a href={l.playlistId ? playlistUrl(l.playlistId) : watchUrl(l.videoId)}>{l.title}</a>{#if l.label}<span class="muted">{` · for ${l.label}`}</span>{/if}{/snippet}
              {#snippet meta()}
                {l.hasPin ? 'PIN protected' : 'No PIN'}{l.allowDownload ? ' · downloads allowed' : ''}
                · opened {plural(l.views, 'time')}{l.lastUsed ? `, last ${relTime(l.lastUsed)}` : ''}
                · by {l.createdBy}
              {/snippet}
              <Badge tone={st.tone}>{st.text}</Badge>
              {#if l.active}<Button variant="ghost" icon="close" label="Switch off" onclick={() => revokeLink(l)} />{/if}
            </ListRow>
          {/each}
        </ul>
      {/if}
      {#if inactiveCount}
        <Button variant="ghost" size="sm" onclick={() => (showRevoked = !showRevoked)}>
          {showRevoked ? 'Hide' : 'Show'} {plural(inactiveCount, 'expired or switched-off link')}
        </Button>
      {/if}
    </section>
  </Page>

  <Dialog bind:open={inviteOpen} title="Invite someone" onclose={() => (inviteError = '')}>
    <p class="muted">You'll get a link to send them. It works once and expires in 7 days.</p>
    <SelectField label="They can" bind:value={inviteRole} options={[
      { value: 'family', label: 'Watch, comment and like (family)' },
      { value: 'admin', label: 'Also invite people and share links (admin)' },
    ]} />
    {#if inviteError}<p class="error" role="alert">{inviteError}</p>{/if}
    {#snippet actions()}
      <Button variant="ghost" onclick={() => (inviteOpen = false)}>Cancel</Button>
      <Button variant="filled" icon="link" onclick={createInvite}>Create invite link</Button>
    {/snippet}
  </Dialog>

  <Dialog open={!!created} title={created?.title} onclose={() => (created = null)}>
    <p class="muted">{created?.text}</p>
    <TextField label="Link" value={created?.url} readonly onfocus={(e) => e.target.select()} />
    {#snippet actions()}
      <p class="copied" role="status">{copied}</p>
      <Button variant="ghost" onclick={() => (created = null)}>Done</Button>
      <Button variant="filled" icon="copy" onclick={copyLink}>Copy link</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  section { padding-top: var(--sp-5); border-top: 1px solid var(--border); }
  header { display: flex; justify-content: space-between; align-items: flex-start; gap: var(--sp-4); margin-bottom: var(--sp-4); }
  h2 { font-size: var(--fs-lg); }
  h3 { font-size: var(--fs-md); margin: var(--sp-5) 0 var(--sp-2); }
  header p { color: var(--text-2); margin-top: var(--sp-1); }
  .muted { color: var(--text-2); font-size: var(--fs-xs); font-weight: 400; }
  .empty { padding: var(--sp-3) 0; }
  .error { color: var(--brand); font-size: var(--fs-sm); }
  .copied { margin-right: auto; align-self: center; color: var(--text-2); font-size: var(--fs-sm); }
  @media (max-width: 655px) {
    header { flex-direction: column; }
  }
</style>
