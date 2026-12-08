<!--
  Admins only: who organizes, and the invite links that bring new
  organizers in (docs/invites.md). A link is made here, shown once with a
  copy button, and sent however the admin likes; whoever opens it and
  signs in becomes an organizer. People are named, never shown by email.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import { inviteStatus, lastSignIn, organizersApi, type Invite, type OrganizerRow } from '../../lib/organizers';
  import { ask, flash } from './dialog.svelte';

  let { meId }: { meId: string } = $props();

  let organizers = $state<OrganizerRow[] | null>(null);
  let invites = $state<Invite[] | null>(null);
  let loadError = $state('');
  let error = $state('');
  let busy = $state(false);

  let note = $state('');
  let isAdmin = $state(false);
  let days = $state(7);
  let noteError = $state('');

  let made = $state<{ invite: Invite; url: string } | null>(null);
  let copied = $state('');
  let linkInput = $state<HTMLInputElement | null>(null);

  const people = $derived((organizers ?? []).filter((o) => o.status !== 'disabled'));
  const removed = $derived((organizers ?? []).filter((o) => o.status === 'disabled'));
  const open = $derived((invites ?? []).filter((i) => i.status === 'open'));
  const past = $derived((invites ?? []).filter((i) => i.status !== 'open'));

  async function reload() {
    [organizers, invites] = await Promise.all([organizersApi.list(), organizersApi.invites()]);
  }
  function load() {
    loadError = '';
    reload().catch((e) => (loadError = e.message));
  }
  $effect(load);

  async function create(e: SubmitEvent) {
    e.preventDefault();
    if (busy) return;
    noteError = note.includes('@') ? 'Name the person rather than giving an email address: the note is shown on the join page.' : '';
    if (noteError) return;
    busy = true;
    error = '';
    try {
      made = await organizersApi.invite({ note: note.trim(), isAdmin, days });
      copied = '';
      note = '';
      isAdmin = false;
      await reload();
      await tick();
      linkInput?.select();
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      if ((err as { field?: string }).field === 'note') noteError = msg;
      else error = msg;
    } finally {
      busy = false;
    }
  }

  async function copy() {
    if (!made) return;
    try {
      await navigator.clipboard.writeText(made.url);
      copied = 'Copied.';
    } catch {
      linkInput?.select();
      copied = 'Selected: press ⌘C or Ctrl+C to copy.';
    }
  }

  async function act(run: () => Promise<unknown>, done: string) {
    if (busy) return;
    busy = true;
    error = '';
    try {
      await run();
      flash(done);
      await reload();
    } catch (err) {
      error = err instanceof Error ? err.message : String(err);
    } finally {
      busy = false;
    }
  }

  async function revoke(i: Invite) {
    const ok = await ask({
      title: i.note ? `Revoke the invite for “${i.note}”?` : 'Revoke this invite?',
      body: 'The link stops working at once. You can make a new one.',
      confirm: 'Revoke invite',
      danger: true,
    });
    if (ok) act(() => organizersApi.revoke(i.id), 'Invite revoked.');
  }

  async function remove(o: OrganizerRow) {
    const ok = await ask({
      title: `Remove ${o.name}?`,
      body:
        o.status === 'invited'
          ? 'Their email invitation is withdrawn.'
          : 'They are signed out of Organizers and their API keys stop working. An invite link brings them back.',
      confirm: 'Remove',
      danger: true,
    });
    if (ok) act(() => organizersApi.remove(o.id), `Removed ${o.name}.`);
  }
</script>

<div class="head">
  <h2>Organizers</h2>
</div>
<p class="muted">
  Invite someone with a link: it works once, for the days you choose. Whoever opens it signs in, or creates an account,
  and joins. Send it however you like.
</p>

{#if made}
  <section class="made" aria-labelledby="made-title">
    <h3 id="made-title">Copy the invite link now</h3>
    <p class="muted">You won't see it again. Anyone with it can join until it's used{made.invite.note ? `; it's for ${made.invite.note}` : ''}.</p>
    <div class="secret">
      <label class="sr" for="new-link">Invite link</label>
      <input id="new-link" readonly value={made.url} bind:this={linkInput} onfocus={(e) => e.currentTarget.select()} />
      <button type="button" class="button primary" onclick={copy}>Copy</button>
    </div>
    <p class="msg" role="status">{copied}</p>
    <button type="button" class="button" onclick={() => (made = null)}>Done</button>
  </section>
{/if}

<form class="new" onsubmit={create} novalidate>
  <h3>New invite</h3>
  <div class="field">
    <label for="invite-note">Who it's for <span class="muted">(optional, shown on the join page)</span></label>
    <input id="invite-note" bind:value={note} maxlength="200" placeholder="Ada"
      aria-invalid={noteError ? 'true' : undefined} aria-describedby="invite-note-msg" />
    <p class="msg" class:error={noteError} id="invite-note-msg">{noteError}</p>
  </div>
  <label class="choice"><input type="checkbox" bind:checked={isAdmin} /> Make them an admin <span class="muted">(can invite and remove organizers)</span></label>
  <div class="field narrow">
    <label for="invite-days">Link works for</label>
    <select id="invite-days" bind:value={days}>
      {#each [1, 3, 7, 14, 30] as d (d)}<option value={d}>{d === 1 ? '1 day' : `${d} days`}</option>{/each}
    </select>
  </div>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  <button type="submit" class="button primary" disabled={busy}>Create invite link</button>
</form>

{#if loadError}
  <p class="error" role="alert">{loadError}</p>
  <button type="button" class="button" onclick={load}>Try again</button>
{:else if !organizers || !invites}
  <p class="muted" role="status">Loading organizers…</p>
{:else}
  {#if open.length}
    <h3>Open invites</h3>
    <ul class="rows">
      {#each open as i (i.id)}
        <li>
          <span class="text">
            <span class="title">{i.note || 'Invite'}{#if i.isAdmin}<span class="badge">admin</span>{/if}</span>
            <span class="muted">{inviteStatus(i)} · made by {i.createdBy}</span>
          </span>
          <button type="button" class="button danger small" disabled={busy} onclick={() => revoke(i)}>
            Revoke<span class="sr"> invite {i.note}</span>
          </button>
        </li>
      {/each}
    </ul>
  {/if}

  <h3>Organizers</h3>
  <ul class="rows">
    {#each people as o (o.id)}
      <li>
        <span class="text">
          <span class="title">{o.name}{#if o.isAdmin}<span class="badge">admin</span>{/if}{#if o.id === meId}<span class="muted"> (you)</span>{/if}</span>
          <span class="muted">{lastSignIn(o)}</span>
        </span>
        {#if o.id !== meId}
          <button type="button" class="button danger small" disabled={busy} onclick={() => remove(o)}>
            Remove<span class="sr"> {o.name}</span>
          </button>
        {/if}
      </li>
    {/each}
  </ul>

  {#if removed.length || past.length}
    <h3>Removed organizers and past invites</h3>
    <ul class="rows">
      {#each removed as o (o.id)}
        <li class="ended"><span class="text"><span class="title">{o.name}</span><span class="muted">Removed · {lastSignIn(o)}</span></span></li>
      {/each}
      {#each past as i (i.id)}
        <li class="ended">
          <span class="text">
            <span class="title">{i.note || 'Invite'}{#if i.isAdmin}<span class="badge">admin</span>{/if}</span>
            <span class="muted">{inviteStatus(i)} · made by {i.createdBy}</span>
          </span>
        </li>
      {/each}
    </ul>
  {/if}
{/if}

<style>
  h2 {
    margin: 0;
    font-size: 22px;
  }
  h3 {
    margin: 22px 0 6px;
    font-size: 12px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.1em;
    color: var(--muted);
  }
  .made {
    margin: 16px 0;
    padding: 14px 16px;
    border-radius: 12px;
    background: var(--highlight);
  }
  .made h3 {
    margin-top: 0;
    color: var(--warn);
  }
  .secret {
    display: flex;
    gap: 8px;
  }
  .secret input {
    flex: 1;
    min-width: 0;
    padding: 8px;
    border: 1px solid var(--input-border);
    border-radius: 8px;
    background: var(--surface);
    color: var(--text);
    font-family: var(--mono);
    font-size: 13px;
  }
  .msg {
    min-height: 1em;
    margin: 4px 0 8px;
    font-size: 13px;
    color: var(--success);
  }
  .new {
    margin-top: 8px;
  }
  .choice {
    display: flex;
    align-items: baseline;
    flex-wrap: wrap;
    gap: 6px;
    margin: 6px 0 12px;
    font-size: 14px;
    font-weight: normal;
  }
  .choice input {
    display: inline;
    width: auto;
    margin: 0;
  }
  .narrow {
    max-width: 200px;
  }
  .rows {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .rows li {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 6px;
    border-bottom: 1px solid var(--border);
  }
  .rows li.ended {
    opacity: 0.7;
  }
  .text {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-width: 0;
    gap: 2px;
  }
  .title {
    font-weight: bold;
    overflow-wrap: anywhere;
  }
  .badge {
    margin-left: 6px;
    font-weight: normal;
  }
  .sr {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
    white-space: nowrap;
  }
</style>
