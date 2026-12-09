<!--
  The organizer's own API keys: make one for an agent or a script (shown
  once, with a copy button), see what each can do and when it was last
  used, and revoke it. Keys act as the organizer who made them.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import { keyStatus, keysApi, lastUsed, lifetimes, presetScopes, scopes, type ApiKey } from '../../lib/apiKeys';
  import { ask, flash } from './dialog.svelte';
  import { link } from './router.svelte';

  let { isAdmin = false }: { isAdmin?: boolean } = $props();

  let keys = $state<ApiKey[] | null>(null);
  let loadError = $state('');
  let error = $state('');
  let busy = $state(false);

  let name = $state('');
  let access = $state<'read-only' | 'all' | 'custom'>('read-only');
  let chosen = $state<string[]>([]);
  let days = $state(90);
  let nameError = $state('');

  let made = $state<{ key: ApiKey; secret: string } | null>(null);
  let copied = $state('');
  let secretInput = $state<HTMLInputElement | null>(null);

  const offered = $derived(scopes.filter((s) => isAdmin || !s.adminOnly));
  const granted = $derived(access === 'custom' ? chosen : presetScopes(access, isAdmin));
  const active = $derived((keys ?? []).filter((k) => k.status === 'active'));
  const ended = $derived((keys ?? []).filter((k) => k.status !== 'active'));
  const origin = typeof location === 'undefined' ? '' : location.origin;

  function load() {
    loadError = '';
    keysApi.list().then((k) => (keys = k), (e) => (loadError = e.message));
  }
  $effect(load);

  async function create(e: SubmitEvent) {
    e.preventDefault();
    if (busy) return;
    nameError = name.trim() ? '' : 'Name the key after where it will be used, such as "Claude Code on my laptop".';
    error = granted.length ? '' : 'Choose at least one thing the key may do.';
    if (nameError || error) return;
    busy = true;
    try {
      const body = access === 'custom' ? { name, scopes: chosen, expiresInDays: days } : { name, preset: access, expiresInDays: days };
      made = await keysApi.create(body);
      copied = '';
      name = '';
      keys = await keysApi.list();
      await tick();
      secretInput?.select();
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      if ((err as { field?: string }).field === 'name') nameError = msg;
      else error = msg;
    } finally {
      busy = false;
    }
  }

  async function copy() {
    if (!made) return;
    try {
      await navigator.clipboard.writeText(made.secret);
      copied = 'Copied.';
    } catch {
      secretInput?.select();
      copied = 'Selected: press ⌘C or Ctrl+C to copy.';
    }
  }

  async function revoke(k: ApiKey) {
    const ok = await ask({
      title: `Revoke “${k.name}”?`,
      body: 'Anything using this key stops working at once. This cannot be undone; you can make a new key.',
      confirm: 'Revoke key',
      danger: true,
    });
    if (!ok || busy) return;
    busy = true;
    error = '';
    try {
      await keysApi.revoke(k.id);
      flash(`Revoked “${k.name}”.`);
      keys = await keysApi.list();
    } catch (err) {
      error = err instanceof Error ? err.message : String(err);
    } finally {
      busy = false;
    }
  }
</script>

<div class="head">
  <h2>API keys</h2>
</div>
<p class="muted">
  A key lets an agent such as Claude Code, or a script, use the organizer API and the MCP server at
  <code>{origin}/admin/mcp</code>. It acts as you, can do only what you allow, and is shown once.
  <a href="/admin/docs" onclick={link}>How to use a key</a>.
</p>

{#if made}
  <section class="made" aria-labelledby="made-title">
    <h3 id="made-title">Copy your new key now</h3>
    <p class="muted">You won't see it again. Keep it out of files you commit or share.</p>
    <div class="secret">
      <label class="sr" for="new-secret">Key for {made.key.name}</label>
      <input id="new-secret" readonly value={made.secret} bind:this={secretInput} onfocus={(e) => e.currentTarget.select()} />
      <button type="button" class="button primary" onclick={copy}>Copy</button>
    </div>
    <p class="msg" role="status">{copied}</p>
    <p class="muted">Connect Claude Code (the key stays in your shell, not in the command):</p>
    <pre>export BEERME_API_KEY='…'
claude mcp add --transport http beerme-admin {origin}/admin/mcp \
  --header "Authorization: Bearer $BEERME_API_KEY"</pre>
    <button type="button" class="button" onclick={() => (made = null)}>Done</button>
  </section>
{/if}

<form class="new" onsubmit={create} novalidate>
  <h3>New key</h3>
  <div class="field">
    <label for="key-name">Name</label>
    <input id="key-name" bind:value={name} maxlength="80" placeholder="Claude Code on my laptop"
      aria-invalid={nameError ? 'true' : undefined} aria-describedby="key-name-msg" />
    <p class="msg" class:error={nameError} id="key-name-msg">{nameError}</p>
  </div>
  <fieldset class="field">
    <legend class="label">What it may do</legend>
    <label class="choice"><input type="radio" bind:group={access} value="read-only" /> Read only <span class="muted">(look, never change)</span></label>
    <label class="choice"><input type="radio" bind:group={access} value="all" /> Everything you can do</label>
    <label class="choice"><input type="radio" bind:group={access} value="custom" /> Choose…</label>
    {#if access === 'custom'}
      <div class="scopes">
        {#each offered as s (s.id)}
          <label class="choice"><input type="checkbox" bind:group={chosen} value={s.id} /> {s.label} <code>{s.id}</code></label>
        {/each}
      </div>
    {/if}
  </fieldset>
  <div class="field narrow">
    <label for="key-days">Expires after</label>
    <select id="key-days" bind:value={days}>
      {#each lifetimes as l (l.days)}<option value={l.days}>{l.label}</option>{/each}
    </select>
  </div>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  <button type="submit" class="button primary" disabled={busy}>Create key</button>
</form>

{#if loadError}
  <p class="error" role="alert">{loadError}</p>
  <button type="button" class="button" onclick={load}>Try again</button>
{:else if !keys}
  <p class="muted" role="status">Loading keys…</p>
{:else if keys.length === 0}
  <p class="muted">You have no keys yet.</p>
{:else}
  {#snippet row(k: ApiKey)}
    <li class:ended={k.status !== 'active'}>
      <span class="text">
        <span class="title">{k.name}</span>
        <span class="muted"><code>{k.prefix}…</code> · {keyStatus(k)} · {lastUsed(k)}</span>
        <span class="muted small">{k.scopes.join(', ')}</span>
      </span>
      {#if k.status === 'active'}
        <button type="button" class="button danger small" disabled={busy} onclick={() => revoke(k)}>
          Revoke<span class="sr"> {k.name}</span>
        </button>
      {:else}
        <span class="badge">{k.status}</span>
      {/if}
    </li>
  {/snippet}
  {#if active.length}
    <h3>Active</h3>
    <ul class="rows">{#each active as k (k.id)}{@render row(k)}{/each}</ul>
  {/if}
  {#if ended.length}
    <h3>Revoked and expired</h3>
    <ul class="rows">{#each ended as k (k.id)}{@render row(k)}{/each}</ul>
  {/if}
{/if}

<style>
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }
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
  code {
    font-size: 12px;
    overflow-wrap: anywhere;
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
  pre {
    margin: 4px 0 12px;
    padding: 10px;
    border-radius: 8px;
    background: var(--sunken);
    font-family: var(--mono);
    font-size: 12px;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .new {
    margin-top: 8px;
  }
  fieldset {
    border: 0;
    padding: 0;
  }
  legend {
    padding: 0;
    font-weight: 600;
    font-size: 14px;
  }
  /* fieldset raises these over admin.css's .field > label and .field input. */
  fieldset.field .choice {
    display: flex;
    align-items: baseline;
    flex-wrap: wrap;
    gap: 6px;
    margin: 6px 0;
    font-size: 14px;
    font-weight: normal;
  }
  fieldset.field .choice input {
    display: inline;
    width: auto;
    margin: 0;
    padding: 0;
  }
  .scopes {
    margin-left: 22px;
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
  .small {
    font-size: 12px;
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
