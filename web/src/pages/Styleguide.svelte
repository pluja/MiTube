<script>
  import Page from '../ui/Page.svelte';
  import Button from '../ui/Button.svelte';
  import Chip from '../ui/Chip.svelte';
  import ChipSelect from '../ui/ChipSelect.svelte';
  import FaceTile from '../ui/FaceTile.svelte';
  import Avatar from '../ui/Avatar.svelte';
  import Icon from '../ui/Icon.svelte';
  import VideoCard from '../ui/VideoCard.svelte';
  import Thumbnail from '../ui/Thumbnail.svelte';
  import ExpandableText from '../ui/ExpandableText.svelte';
  import TextField from '../ui/TextField.svelte';
  import SelectField from '../ui/SelectField.svelte';
  import Checkbox from '../ui/Checkbox.svelte';
  import Badge from '../ui/Badge.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import Menu from '../ui/Menu.svelte';
  import MenuItem from '../ui/MenuItem.svelte';
  import TagInput from '../ui/TagInput.svelte';
  import ProgressBar from '../ui/ProgressBar.svelte';
  import TimeText from '../ui/TimeText.svelte';
  import ListRow from '../ui/ListRow.svelte';
  import { icons } from '../ui/icons.js';
  import { api } from '../lib/api.js';
  import { showToast } from '../lib/toast.svelte.js';
  import { showUndo, showError } from '../lib/toast.svelte.js';
  import { confirmDialog } from '../lib/confirm.svelte.js';

  const colors = ['bg', 'surface', 'surface-hover', 'surface-active', 'text', 'text-2', 'border', 'brand', 'brand-2', 'focus'];
  const sample = { id: 'sample', title: 'A sample memory with a fairly long title that wraps', date: '2024-06-01', duration: 754, people: ['Maya', 'Leo'], description: 'Description text.' };
  let video = $state(sample);
  api.videos({ limit: 1 }).then((r) => r.items[0] && (video = r.items[0])).catch(() => {});
  let chip = $state('All');
  let year = $state('');
  let faceOn = $state(true);
  let text = $state('');
  let pick = $state('7');
  let checked = $state(true);
  let dialog = $state(false);
  let people = $state(['Maya', 'Leo']);
  let notes = $state('');

  const names = ['John', 'Johanna', 'Anna Smith', 'María José', 'Sophie Martin', 'Lucas Brown', 'Emma Wilson',
    'Noah Davies', 'Olivia Taylor', 'Liam Moore', 'Chloé Dubois', 'Mateo García', 'Zoë Clark', 'Søren Berg',
    'Ana Lima', 'Leo Rossi', 'Mia Novak', 'Ethan Hughes', 'Grace Kim', 'Ingrid Olsen'];
  const speeds = [{ value: 0.5, label: 'Slow' }, { value: 1, label: 'Normal' }, { value: 2, label: 'Fast' }];
  let speed = $state(1);
  let favourite = $state('Anna Smith');
  let typed = $state('');
  let tagged = $state(['John']);
  let filmedBy = $state('');
</script>

<Page title="Design system">
  {#snippet subtitle()}
    <p class="lead">Tokens live in <code>src/ui/tokens.css</code>; components in <code>src/ui/</code>. Pages only compose these.</p>
  {/snippet}

  <section>
    <h2>Color</h2>
    <div class="swatches">
      {#each colors as c}
        <div class="swatch"><span style:background="var(--{c})"></span><code>--{c}</code></div>
      {/each}
    </div>
  </section>

  <section>
    <h2>Type</h2>
    <p style="font-size: var(--fs-xl); font-weight: 700">XL 24 · Page heading</p>
    <p style="font-size: var(--fs-lg); font-weight: 700">LG 20 · Video title</p>
    <p style="font-size: var(--fs-md); font-weight: 600">MD 16 · Card title</p>
    <p style="font-size: var(--fs-sm)">SM 14 · Body text</p>
    <p style="font-size: var(--fs-xs); color: var(--text-2)">XS 12 · Metadata</p>
  </section>

  <section>
    <h2>Button</h2>
    <div class="row">
      <Button>Tonal</Button>
      <Button variant="filled">Filled</Button>
      <Button variant="ghost">Ghost</Button>
      <Button variant="brand">Brand</Button>
      <Button icon="share" onclick={() => showToast('Toast!')}>With icon</Button>
      <Button size="sm" icon="download">Small</Button>
      <Button icon="menu" label="Icon only" variant="ghost" />
      <Button icon="close" label="Icon only tonal" />
      <Button disabled>Disabled</Button>
    </div>
  </section>

  <section>
    <h2>Chip</h2>
    <div class="row">
      {#each ['All', '2026', '#holiday', '#milestones'] as c}
        <Chip selected={chip === c} onclick={() => (chip = c)}>{c}</Chip>
      {/each}
      <ChipSelect label="Year" any="Any year" value={year} onchange={(v) => (year = v)}
        options={[{ value: '2026', count: 12 }, { value: '2025', count: 30 }]} />
    </div>
  </section>

  <section>
    <h2>Avatar</h2>
    <div class="row">
      <Avatar name="Maya" size={24} /><Avatar name="Leo" /><Avatar name="Grandma Rose" size={48} /><Avatar size={72} />
    </div>
  </section>

  <section>
    <h2>FaceTile</h2>
    <div class="row" style="width: 120px">
      <FaceTile src={video.thumb} caption="2005" title="Click to leave out" selected={faceOn} onclick={() => (faceOn = !faceOn)} href="#" />
    </div>
  </section>

  <section>
    <h2>Icon</h2>
    <div class="icons">
      {#each Object.keys(icons) as name}<div class="icon"><Icon {name} /><code>{name}</code></div>{/each}
    </div>
  </section>

  <section>
    <h2>Thumbnail</h2>
    <div class="cards"><Thumbnail {video} preview /><Thumbnail video={{ ...sample, thumb: '' }} /></div>
  </section>

  <section>
    <h2>VideoCard</h2>
    <div class="cards">
      <div><code>grid</code><VideoCard {video} /></div>
      <div><code>compact</code><VideoCard {video} variant="compact" /></div>
      <div><code>skeleton</code><VideoCard /></div>
    </div>
    <div style="margin-top: 24px"><code>row</code><VideoCard {video} variant="row" /></div>
  </section>

  <section>
    <h2>Form fields</h2>
    <div class="form">
      <TextField label="TextField" bind:value={text} placeholder="Type here" hint="Optional hint text" />
      <TextField label="With error" value="1234567" error="The PIN must be 4 to 8 digits." />
      <SelectField label="SelectField" bind:value={pick} options={[{ value: '1', label: '1 day' }, { value: '7', label: '1 week' }]} />
      <Checkbox label="Checkbox" hint="With a hint underneath" bind:checked />
      <TextField label="TextField multiline" bind:value={notes} multiline placeholder="Grows as you type" />
      <TagInput label="TagInput" bind:values={people} suggestions={['Grandma', 'Grandpa']} placeholder="Add a name" />
    </div>
  </section>

  <section>
    <h2>Select &amp; suggestions</h2>
    <p>Over 8 options, a list gets a box that filters them, forgiving accents and typos: try “jonh” or “maria jose”.
      Name and tag fields suggest the same way, best match highlighted so Enter takes it; the last entry adds what you
      typed as new.</p>
    <div class="form">
      <SelectField label="SelectField, few options" bind:value={speed} options={speeds} />
      <SelectField label="SelectField, many options" bind:value={favourite} options={names.map((n) => ({ value: n }))} />
      <TextField label="TextField with suggestions" bind:value={typed} suggestions={names} placeholder="Type “jonh”" />
      <TagInput label="TagInput with suggestions" bind:values={tagged} suggestions={names} placeholder="Add a name, press Enter" />
    </div>
    <div class="row" style="margin-top: var(--sp-4)">
      <ChipSelect label="Filmed by" any="Anyone" value={filmedBy} onchange={(v) => (filmedBy = v)}
        options={names.map((n, i) => ({ value: n, count: (i * 7) % 23 + 1 }))} />
    </div>
  </section>

  <section>
    <h2>ProgressBar</h2>
    <div class="bars"><ProgressBar value={0.45} /><ProgressBar value={1} tone="good" /><ProgressBar /></div>
  </section>

  <section>
    <h2>Badge</h2>
    <div class="row"><Badge>Neutral</Badge><Badge tone="good">Expires in 7 days</Badge><Badge tone="warn">Admin</Badge><Badge tone="bad">Switched off</Badge></div>
  </section>

  <section>
    <h2>ListRow</h2>
    <ul class="rows">
      <ListRow>
        {#snippet lead()}<Avatar name="Grandma" size={40} />{/snippet}
        {#snippet title()}Grandma{/snippet}
        {#snippet meta()}Joined Mar 3, 2026{/snippet}
        <Badge>Family</Badge>
        <Button variant="ghost" icon="key" label="Reset password" />
      </ListRow>
      <ListRow icon="link" dim>
        {#snippet title()}Christmas Eve{/snippet}
        {#snippet meta()}PIN protected · opened 4 times{/snippet}
        <Badge tone="neutral">Expired</Badge>
      </ListRow>
    </ul>
  </section>

  <section>
    <h2>Menu &amp; Dialog</h2>
    <div class="row">
      <Menu align="left">
        {#snippet trigger({ toggle })}<Button icon="more" onclick={toggle}>Open menu</Button>{/snippet}
        <MenuItem icon="link">Copy family link</MenuItem>
        <MenuItem icon="lock">Create guest link…</MenuItem>
      </Menu>
      <Button onclick={() => (dialog = true)}>Open dialog</Button>
    </div>
    <Dialog bind:open={dialog} title="Dialog title">
      <p>Dialogs use the native &lt;dialog&gt; element: focus trap and Esc for free.</p>
      {#snippet actions()}<Button variant="ghost" onclick={() => (dialog = false)}>Cancel</Button><Button variant="filled" onclick={() => (dialog = false)}>OK</Button>{/snippet}
    </Dialog>
  </section>

  <section>
    <h2>Toast &amp; ConfirmDialog</h2>
    <p>One toast at a time. An error stays until it's dismissed; Ctrl+Z runs Undo. For what can't be undone, ask with
      confirmDialog(); the button that destroys something is marked.</p>
    <div class="row">
      <Button onclick={() => showToast('Saved')}>Toast</Button>
      <Button onclick={() => showUndo('Hid "A sample memory"', () => showToast('Put back "A sample memory"'))}>With Undo</Button>
      <Button onclick={() => showError("Couldn't reach MiTube. Check your connection.")}>Error</Button>
      <Button variant="danger" onclick={async () => {
        const question = { title: 'Delete the playlist "Summer"?', message: 'The videos themselves stay.', confirmLabel: 'Delete playlist', danger: true };
        showToast((await confirmDialog(question)) ? 'Deleted' : 'Kept');
      }}>Delete…</Button>
    </div>
  </section>

  <section>
    <h2>TimeText</h2>
    <p><TimeText text="Timestamps like 0:12 or 1:02:03 become links." onseek={(t) => showToast(`Seek to ${t}s`)} /></p>
  </section>

  <section>
    <h2>ExpandableText</h2>
    <ExpandableText text={'Line one of a long description.\nLine two.\nLine three.\nLine four, hidden until expanded.\nLine five.'} />
  </section>
</Page>

<style>
  .lead { color: var(--text-2); margin-top: var(--sp-2); }
  section { padding-top: var(--sp-5); border-top: 1px solid var(--border); }
  h2 { font-size: var(--fs-lg); margin-bottom: var(--sp-4); }
  section > p { margin-bottom: var(--sp-2); }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-3); }
  .swatches { display: grid; grid-template-columns: repeat(auto-fill, minmax(140px, 1fr)); gap: var(--sp-3); }
  .swatch { display: flex; flex-direction: column; gap: var(--sp-1); }
  .swatch span { height: 56px; border-radius: var(--r-sm); border: 1px solid var(--border); }
  .form { display: grid; grid-template-columns: repeat(auto-fill, minmax(260px, 1fr)); gap: var(--sp-4); align-items: start; }
  .bars { display: flex; flex-direction: column; gap: var(--sp-4); max-width: 480px; }
  .icons { display: grid; grid-template-columns: repeat(auto-fill, minmax(100px, 1fr)); gap: var(--sp-3); }
  .icon { display: flex; flex-direction: column; align-items: center; gap: var(--sp-1); padding: var(--sp-3); border-radius: var(--r-sm); background: var(--surface); }
  .cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 300px), 1fr)); gap: var(--sp-5); align-items: start; }
  code { font-size: var(--fs-xs); color: var(--text-2); display: block; margin-bottom: var(--sp-2); }
  .lead code { display: inline; }
</style>
