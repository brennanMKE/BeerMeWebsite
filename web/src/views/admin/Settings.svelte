<!--
  Settings, for admin organizers: the location's Bluesky and Mastodon
  accounts, the switch that pauses all posting, and the post templates and
  hashtags. Credentials are write-only: the form never shows a saved app
  password or token, and leaving the field blank keeps it.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import {
    hashtagProblem, kindName, networkName, parseHashtags, socialApi, unknownPlaceholders,
    type Connection, type Kind, type Network, type SocialStatus,
  } from '../../lib/social';
  import { ask, flash } from './dialog.svelte';

  let { slug, isAdmin }: { slug: string; isAdmin: boolean } = $props();

  let status = $state<SocialStatus | null>(null);
  let loadError = $state('');

  type Form = { account: string; secret: string; service: string; error: string; field: string; busy: boolean };
  const blank = (account = ''): Form => ({ account, secret: '', service: '', error: '', field: '', busy: false });
  let forms = $state<Record<Network, Form>>({ bluesky: blank('sf.beerbeerbeer.me'), mastodon: blank() });

  let templates = $state<Record<Kind, string>>({ announce: '', reminder: '', cancelled: '' });
  let hashtags = $state('');
  let delay = $state(2);
  let reminderTime = $state('10:00');
  let reviewFirst = $state(false);
  let settingsError = $state('');
  let settingsBusy = $state(false);
  let pauseBusy = $state(false);

  const kinds: Kind[] = ['announce', 'reminder', 'cancelled'];
  const networks: Network[] = ['bluesky', 'mastodon'];

  function adopt(s: SocialStatus) {
    status = s;
    for (const c of s.connections ?? []) {
      if (c.connected) forms[c.network] = { ...blank(c.account ?? ''), service: c.service ?? '' };
    }
    if (s.settings) {
      templates = { ...s.settings.templates };
      hashtags = s.settings.hashtags.map((h) => '#' + h).join(' ');
      delay = s.settings.announceDelayMinutes;
      reminderTime = s.settings.reminderTime;
      reviewFirst = s.settings.reviewFirst;
    }
  }

  function load() {
    loadError = '';
    socialApi.status(slug).then(adopt, (e) => (loadError = e.message));
  }
  $effect(() => {
    if (isAdmin) load();
  });

  const conn = (n: Network): Connection =>
    status?.connections?.find((c) => c.network === n) ?? { network: n, connected: false };

  function setConnection(c: Connection) {
    if (!status) return;
    status = { ...status, connections: (status.connections ?? []).map((x) => (x.network === c.network ? c : x)) };
  }

  function describe(c: Connection): string {
    if (!c.connected) return 'Not connected.';
    if (c.status === 'ok') return `Connected as ${c.accountName}.`;
    if (c.status === 'error') return `Saved, but the last test failed: ${c.lastError}`;
    return 'Saved, not tested yet.';
  }

  async function save(n: Network, e: SubmitEvent) {
    e.preventDefault();
    const f = forms[n];
    if (f.busy) return;
    f.error = '';
    f.field = '';
    if (!f.account.trim()) {
      f.error = n === 'bluesky' ? 'Give the handle, such as sf.beerbeerbeer.me.' : 'Give the instance, such as https://mastodon.social.';
      f.field = 'account';
    } else if (!conn(n).connected && !f.secret.trim()) {
      f.error = n === 'bluesky' ? 'Paste the app password.' : 'Paste the access token.';
      f.field = 'secret';
    }
    if (f.error) {
      document.getElementById(`${n}-${f.field}`)?.focus();
      return;
    }
    f.busy = true;
    try {
      const c = await socialApi.connect(slug, n, { account: f.account.trim(), secret: f.secret.trim() || undefined, service: f.service.trim() || undefined });
      setConnection(c);
      forms[n] = { ...blank(c.account ?? ''), service: c.service ?? '' };
      flash(c.status === 'ok' ? `${networkName[n]} connected as ${c.accountName}.` : `${networkName[n]} saved, but the test failed.`);
    } catch (err) {
      f.error = err instanceof Error ? err.message : String(err);
      f.field = (err as { field?: string }).field ?? '';
      await tick();
      if (f.field) document.getElementById(`${n}-${f.field}`)?.focus();
    } finally {
      forms[n].busy = false;
    }
  }

  async function test(n: Network) {
    const f = forms[n];
    if (f.busy) return;
    f.busy = true;
    f.error = '';
    try {
      const c = await socialApi.test(slug, n);
      setConnection(c);
      flash(c.status === 'ok' ? `${networkName[n]} works: ${c.accountName}.` : `${networkName[n]} test failed.`);
    } catch (err) {
      f.error = err instanceof Error ? err.message : String(err);
    } finally {
      f.busy = false;
    }
  }

  async function disconnect(n: Network) {
    const ok = await ask({
      title: `Disconnect ${networkName[n]}?`,
      body: `The saved ${n === 'bluesky' ? 'app password' : 'access token'} is deleted, and posts waiting to go to ${networkName[n]} are cancelled. Posts already sent stay up.`,
      confirm: 'Disconnect',
      danger: true,
    });
    if (!ok) return;
    try {
      setConnection(await socialApi.disconnect(slug, n));
      forms[n] = blank(n === 'bluesky' ? 'sf.beerbeerbeer.me' : '');
      flash(`${networkName[n]} disconnected.`);
    } catch (err) {
      forms[n].error = err instanceof Error ? err.message : String(err);
    }
  }

  async function setPaused(paused: boolean) {
    if (paused) {
      const ok = await ask({
        title: 'Pause all posting?',
        body: 'Nothing is sent to Bluesky or Mastodon, for any event, until an admin resumes. Posts due meanwhile go when you resume.',
        confirm: 'Pause posting',
        danger: true,
      });
      if (!ok) return;
    }
    pauseBusy = true;
    try {
      const s = await socialApi.pause(paused);
      if (status) status = { ...status, paused: s.paused, pausedBy: s.pausedBy };
      flash(paused ? 'Posting is paused.' : 'Posting resumed.');
    } catch (err) {
      settingsError = err instanceof Error ? err.message : String(err);
    } finally {
      pauseBusy = false;
    }
  }

  const tags = $derived(parseHashtags(hashtags));
  const tagProblem = $derived(hashtagProblem(tags));
  const placeholderProblems = $derived(
    Object.fromEntries(kinds.map((k) => [k, unknownPlaceholders(templates[k], status?.settings?.placeholders ?? [])])) as Record<Kind, string[]>,
  );

  async function saveSettings(e: SubmitEvent) {
    e.preventDefault();
    if (settingsBusy) return;
    settingsError = '';
    const badKind = kinds.find((k) => placeholderProblems[k].length);
    if (badKind) {
      settingsError = `${placeholderProblems[badKind][0]} is not a placeholder.`;
      document.getElementById('tmpl-' + badKind)?.focus();
      return;
    }
    if (tagProblem) {
      settingsError = tagProblem;
      document.getElementById('hashtags')?.focus();
      return;
    }
    settingsBusy = true;
    try {
      adopt(await socialApi.settings(slug, { templates: $state.snapshot(templates), hashtags: tags, announceDelayMinutes: Number(delay), reminderTime, reviewFirst }));
      flash('Post settings saved. Posts already written keep their text.');
    } catch (err) {
      settingsError = err instanceof Error ? err.message : String(err);
    } finally {
      settingsBusy = false;
    }
  }
</script>

<h2>Settings</h2>
{#if !isAdmin}
  <p>Only admin organizers can change Settings.</p>
{:else if loadError}
  <p class="error" role="alert">{loadError}</p>
  <button type="button" class="button" onclick={load}>Try again</button>
{:else if !status}
  <p class="muted" role="status">Loading the settings…</p>
{:else}
  {#if !status.enabled}
    <p class="notice" role="status">
      Social posting is off on this server: <code>ENCRYPTION_KEY</code> isn't set, so accounts can't be saved. Everything else works.
    </p>
  {/if}
  {#if status.dryRun}
    <p class="notice" role="status">Dry run (<code>SOCIAL_DRY_RUN</code>): posts are recorded as if sent, and nothing reaches Bluesky or Mastodon.</p>
  {/if}

  <section aria-labelledby="posting-h">
    <h3 id="posting-h">Posting</h3>
    {#if status.paused}
      <p><strong>Paused.</strong> Nothing is being sent.
        {#if status.pausedBy === 'environment'}<code>SOCIAL_PAUSED</code> is set on the server; unset it to resume.{/if}
      </p>
      {#if status.pausedBy !== 'environment'}
        <button type="button" class="button go" disabled={pauseBusy} onclick={() => setPaused(false)}>Resume posting</button>
      {/if}
    {:else}
      <p>On. Posts go at their times.</p>
      <button type="button" class="button danger" disabled={pauseBusy} onclick={() => setPaused(true)}>Pause all posting…</button>
    {/if}
  </section>

  <section aria-labelledby="accounts-h">
    <h3 id="accounts-h">Accounts</h3>
    {#each networks as n (n)}
      {@const c = conn(n)}
      {@const f = forms[n]}
      <form class="account" onsubmit={(e) => save(n, e)} novalidate aria-labelledby="{n}-h">
        <h4 id="{n}-h">{networkName[n]}</h4>
        <p class="muted" class:error={c.status === 'error'} id="{n}-state">{describe(c)}</p>
        <div class="field">
          <label for="{n}-account">{n === 'bluesky' ? 'Handle' : 'Instance URL'}</label>
          <input
            id="{n}-account"
            bind:value={forms[n].account}
            autocomplete="off"
            spellcheck="false"
            placeholder={n === 'bluesky' ? 'sf.beerbeerbeer.me' : 'https://mastodon.social'}
            aria-invalid={f.field === 'account' ? 'true' : undefined}
            disabled={!status.enabled}
          />
        </div>
        <div class="field">
          <label for="{n}-secret">{n === 'bluesky' ? 'App password' : 'Access token'}</label>
          <input
            id="{n}-secret"
            type="password"
            bind:value={forms[n].secret}
            autocomplete="new-password"
            spellcheck="false"
            aria-invalid={f.field === 'secret' ? 'true' : undefined}
            aria-describedby="{n}-secret-msg"
            disabled={!status.enabled}
          />
          <p id="{n}-secret-msg" class="msg">
            {#if c.connected}A {n === 'bluesky' ? 'password' : 'token'} is saved and is never shown. Leave this blank to keep it.
            {:else if n === 'bluesky'}In Bluesky: Settings → Privacy and security → App passwords → Add. Not your account password.
            {:else}On the instance: Preferences → Development → New application, with <code>write:statuses</code> and <code>write:media</code>; copy “Your access token”.{/if}
          </p>
        </div>
        {#if n === 'bluesky'}
          <details>
            <summary>Advanced</summary>
            <div class="field">
              <label for="bluesky-service">PDS</label>
              <input id="bluesky-service" bind:value={forms[n].service} placeholder="https://bsky.social" autocomplete="off" aria-invalid={f.field === 'service' ? 'true' : undefined} disabled={!status.enabled} />
            </div>
          </details>
        {/if}
        {#if f.error}<p class="error" role="alert">{f.error}</p>{/if}
        <div class="row">
          <button type="submit" class="button primary small" disabled={f.busy || !status.enabled}>{f.busy ? 'Working…' : 'Save and test'}</button>
          {#if c.connected}
            <button type="button" class="button small" disabled={f.busy || !status.enabled} onclick={() => test(n)}>Test connection</button>
            <button type="button" class="button small danger" disabled={f.busy} onclick={() => disconnect(n)}>Disconnect…</button>
          {/if}
        </div>
      </form>
    {/each}
  </section>

  {#if status.settings}
    <form class="posts" onsubmit={saveSettings} novalidate aria-labelledby="templates-h">
      <h3 id="templates-h">Posts</h3>
      <p class="muted">
        Placeholders: {status.settings.placeholders.join(' ')}. {'{url}'} is the event on this site; {'{hashtags}'} goes on the last line.
      </p>
      {#each kinds as k (k)}
        <div class="field">
          <label for="tmpl-{k}">{kindName[k]}</label>
          <textarea id="tmpl-{k}" rows="4" bind:value={templates[k]} aria-invalid={placeholderProblems[k].length ? 'true' : undefined} aria-describedby="tmpl-{k}-msg"></textarea>
          <p id="tmpl-{k}-msg" class="msg" class:error={placeholderProblems[k].length > 0}>
            {#if placeholderProblems[k].length}{placeholderProblems[k].join(', ')} is not a placeholder.
            {:else if templates[k] !== status.settings.defaults[k]}
              <button type="button" class="linkish" onclick={() => (templates[k] = status!.settings!.defaults[k])}>Use the default</button>
            {/if}
          </p>
        </div>
      {/each}
      <div class="field">
        <label for="hashtags">Hashtags</label>
        <input id="hashtags" bind:value={hashtags} autocomplete="off" spellcheck="false" placeholder="#sanfrancisco #swiftlang"
          aria-invalid={tagProblem ? 'true' : undefined} aria-describedby="hashtags-msg" />
        <p id="hashtags-msg" class="msg" class:error={!!tagProblem}>{tagProblem || 'At most two, lowercase, on the last line of every post.'}</p>
      </div>
      <div class="pair">
        <div class="field">
          <label for="delay">Announce after (minutes)</label>
          <input id="delay" type="number" min="0" max="10080" bind:value={delay} aria-describedby="delay-msg" />
          <p id="delay-msg" class="msg">A grace period after publishing: unpublish in that time and nothing is posted.</p>
        </div>
        <div class="field">
          <label for="reminder">Reminder time</label>
          <input id="reminder" type="time" bind:value={reminderTime} aria-describedby="reminder-msg" />
          <p id="reminder-msg" class="msg">On the day of the event, local time.</p>
        </div>
      </div>
      <div class="check">
        <input id="review" type="checkbox" bind:checked={reviewFirst} />
        <label for="review">Review first: new posts wait as drafts until someone sends or schedules them</label>
      </div>
      {#if settingsError}<p class="error" role="alert">{settingsError}</p>{/if}
      <button type="submit" class="button primary" disabled={settingsBusy}>{settingsBusy ? 'Saving…' : 'Save post settings'}</button>
    </form>
  {/if}
{/if}

<style>
  h2 {
    margin: 0 0 4px;
    font-size: 22px;
  }
  h3 {
    margin: 20px 0 6px;
    font-size: 12px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.1em;
    color: var(--muted);
  }
  h4 {
    margin: 0;
  }
  .notice {
    padding: 8px 12px;
    border-radius: 8px;
    background: var(--highlight);
    color: var(--text);
    font-size: 14px;
  }
  .account {
    margin: 0 0 14px;
    padding: 10px 14px;
    border: 1px solid var(--border);
    border-radius: 12px;
  }
  .account .muted {
    margin: 2px 0 0;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  details {
    margin: 0 0 8px;
    font-size: 14px;
  }
  .pair {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px;
  }
  .check {
    display: flex;
    gap: 8px;
    align-items: flex-start;
    margin: 8px 0 14px;
    font-size: 14px;
  }
  .check input {
    margin-top: 3px;
  }
  .linkish {
    padding: 0;
    border: 0;
    background: none;
    color: var(--link);
    font: inherit;
    cursor: pointer;
    text-decoration: underline;
  }
  @media (max-width: 480px) {
    .pair {
      grid-template-columns: 1fr;
    }
  }
</style>
