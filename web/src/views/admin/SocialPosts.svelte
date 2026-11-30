<!--
  An event's Bluesky and Mastodon posts, in the event editor. Each post's
  text can be changed until it goes, with the network's limit counted live
  (Bluesky 300 graphemes, Mastodon 500 characters, links as 23). Send now
  and Skip ask first; once sent, the post links to itself on the network.
  Posts are written when the event is published (internal/social).
-->
<script lang="ts">
  import type { AdminEvent } from '../../lib/adminApi';
  import {
    editable, kindName, networkName, postLength, postWhen, socialApi, type Post,
  } from '../../lib/social';
  import { ask, flash } from './dialog.svelte';

  let { event, timeZone }: { event: AdminEvent; timeZone: string } = $props();

  let posts = $state<Post[] | null>(null);
  let loadError = $state('');
  let drafts = $state<Record<string, string>>({});
  let times = $state<Record<string, string>>({});
  let errors = $state<Record<string, string>>({});
  let busy = $state('');
  let timer: ReturnType<typeof setTimeout> | null = null;

  async function load() {
    loadError = '';
    try {
      adopt(await socialApi.posts(event.id));
    } catch (e) {
      loadError = e instanceof Error ? e.message : String(e);
    }
  }

  function adopt(list: Post[]) {
    posts = list;
    const d: Record<string, string> = {};
    for (const p of list) d[p.id] = drafts[p.id] !== undefined && editable(p) && dirty(p) ? drafts[p.id] : p.body;
    drafts = d;
    // A post about to go (or going) is looked at again shortly.
    if (timer) clearTimeout(timer);
    const soon = list.some((p) => p.state === 'sending' || (p.state === 'scheduled' && p.scheduledAt && Date.parse(p.scheduledAt) - Date.now() < 20_000));
    if (soon) timer = setTimeout(load, 4000);
  }

  // Again whenever the event is published, cancelled or saved.
  $effect(() => {
    void event.status;
    void event.updatedAt;
    load();
    return () => {
      if (timer) clearTimeout(timer);
    };
  });

  const live = $derived((posts ?? []).filter((p) => p.state !== 'cancelled'));
  const dropped = $derived((posts ?? []).filter((p) => p.state === 'cancelled'));

  const length = (p: Post) => postLength(p.network, drafts[p.id] ?? p.body);
  const over = (p: Post) => length(p) > p.limit;
  const dirty = (p: Post) => (drafts[p.id] ?? p.body) !== p.body;
  const label = (p: Post) => `${networkName[p.network]} ${kindName[p.kind].toLowerCase()}`;

  function replace(updated: Post) {
    if (!posts) return;
    adopt(posts.map((p) => (p.id === updated.id ? updated : p)));
  }

  async function run(p: Post, f: () => Promise<Post>, done: string) {
    if (busy) return;
    busy = p.id;
    errors = { ...errors, [p.id]: '' };
    try {
      const updated = await f();
      drafts = { ...drafts, [p.id]: updated.body };
      replace(updated);
      flash(done);
    } catch (e) {
      errors = { ...errors, [p.id]: e instanceof Error ? e.message : String(e) };
      document.getElementById('post-' + p.id)?.focus();
    } finally {
      busy = '';
    }
  }

  function save(p: Post) {
    if (over(p) || !dirty(p)) return;
    run(p, () => socialApi.update(p.id, { body: drafts[p.id] }), `${label(p)} saved.`);
  }

  async function send(p: Post) {
    const ok = await ask({
      title: `Post to ${networkName[p.network]} now?`,
      body: `The ${kindName[p.kind].toLowerCase()} goes to the location's ${networkName[p.network]} account within seconds.` +
        (dirty(p) ? ' Your changes to the text are saved first.' : '') + ' A post is never sent twice.',
      confirm: 'Post now',
    });
    if (!ok) return;
    if (dirty(p)) {
      if (over(p)) return;
      try {
        await socialApi.update(p.id, { body: drafts[p.id] });
      } catch (e) {
        errors = { ...errors, [p.id]: e instanceof Error ? e.message : String(e) };
        return;
      }
    }
    run(p, () => socialApi.send(p.id), `${label(p)} is on its way.`);
  }

  async function skip(p: Post) {
    const ok = await ask({
      title: `Skip the ${label(p)}?`,
      body: 'It will not be posted. Publishing again after unpublishing writes a fresh one.',
      confirm: 'Skip post',
      danger: true,
    });
    if (ok) run(p, () => socialApi.skip(p.id), `${label(p)} skipped.`);
  }

  function schedule(p: Post) {
    const t = times[p.id];
    if (!t) {
      errors = { ...errors, [p.id]: 'Choose when to send it.' };
      return;
    }
    run(p, () => socialApi.update(p.id, { scheduledAt: new Date(t).toISOString(), ...(dirty(p) ? { body: drafts[p.id] } : {}) }),
      `${label(p)} scheduled.`);
  }

  function staleNote(p: Post) {
    return p.state === 'sent'
      ? 'The event changed after this went out. It is not posted again; post a correction yourself if it matters.'
      : 'The event changed after you edited this text. Check it still says the right thing.';
  }
</script>

<section class="social" aria-labelledby="social-title">
  <h3 id="social-title">Social posts</h3>
  {#if loadError}
    <p class="error" role="alert">{loadError}</p>
    <button type="button" class="button small" onclick={load}>Try again</button>
  {:else if posts === null}
    <p class="muted" role="status">Loading the posts…</p>
  {:else if live.length === 0}
    <p class="muted">
      {#if event.status === 'draft'}
        Publishing writes an announcement and a day-of reminder for each connected account.
      {:else}
        No posts waiting or sent. Posts are written when an event is published to a connected Bluesky or Mastodon account
        (an admin connects them in Settings).
      {/if}
    </p>
  {/if}

  {#each live as p (p.id)}
    <article class="post" aria-labelledby="post-h-{p.id}">
      <div class="head">
        <h4 id="post-h-{p.id}">{networkName[p.network]} · {kindName[p.kind]}</h4>
        <span class="badge state-{p.state}">{p.dryRun ? 'dry run' : p.state}</span>
      </div>
      <p class="muted when">{postWhen(p, timeZone)}</p>
      {#if p.stale}<p class="warn">{staleNote(p)}</p>{/if}
      {#if p.lastError && p.state !== 'sent'}<p class="warn">{p.lastError}</p>{/if}

      {#if editable(p)}
        <div class="field">
          <label for="post-{p.id}">Text for {networkName[p.network]}</label>
          <textarea
            id="post-{p.id}"
            rows="6"
            bind:value={drafts[p.id]}
            aria-invalid={over(p) ? 'true' : undefined}
            aria-describedby="post-{p.id}-count post-{p.id}-msg"
          ></textarea>
          <p id="post-{p.id}-count" class="count" class:error={over(p)}>
            {length(p)} / {p.limit}{over(p) ? ` — ${length(p) - p.limit} over ${networkName[p.network]}'s limit` : ''}
          </p>
          <p id="post-{p.id}-msg" class="msg error" role={errors[p.id] ? 'alert' : undefined}>{errors[p.id] ?? ''}</p>
        </div>
        {#if p.state === 'draft'}
          <div class="field schedule">
            <label for="post-{p.id}-at">Send at</label>
            <input id="post-{p.id}-at" type="datetime-local" bind:value={times[p.id]} />
          </div>
        {/if}
        <div class="row">
          <button type="button" class="button small primary" disabled={!!busy || !dirty(p) || over(p)} onclick={() => save(p)}>
            Save text
          </button>
          {#if p.state === 'draft'}
            <button type="button" class="button small" disabled={!!busy || over(p)} onclick={() => schedule(p)}>Schedule</button>
          {/if}
          <button type="button" class="button small go" disabled={!!busy || over(p)} onclick={() => send(p)}>Send now…</button>
          <button type="button" class="button small danger" disabled={!!busy} onclick={() => skip(p)}>Skip…</button>
        </div>
      {:else}
        <p class="body">{p.body}</p>
        {#if p.remoteUrl}
          <p><a href={p.remoteUrl} target="_blank" rel="noopener">View on {networkName[p.network]}</a></p>
        {/if}
      {/if}
    </article>
  {/each}

  {#if dropped.length}
    <details>
      <summary>Not sent ({dropped.length})</summary>
      <ul>
        {#each dropped as p (p.id)}
          <li>{networkName[p.network]} · {kindName[p.kind]}{p.lastError ? `: ${p.lastError}` : ''}</li>
        {/each}
      </ul>
    </details>
  {/if}
</section>

<style>
  .social {
    margin: 18px 0 14px;
    padding: 6px 18px 12px;
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--surface);
  }
  h3 {
    margin: 10px 0 6px;
    font-size: 12px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.1em;
    color: var(--muted);
  }
  .post {
    padding: 8px 0 10px;
    border-top: 1px solid var(--border);
  }
  .head {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  h4 {
    margin: 0;
    font-size: 15px;
  }
  .when,
  .warn {
    margin: 4px 0;
    font-size: 13px;
  }
  .field {
    margin: 8px 0;
  }
  .count {
    margin: 4px 0 0;
    font-size: 13px;
    color: var(--muted);
    text-align: right;
  }
  .count.error {
    color: var(--danger);
    font-weight: bold;
  }
  .schedule input {
    max-width: 260px;
  }
  .body {
    margin: 6px 0;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    font-size: 14px;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .badge.state-sent {
    color: var(--success);
  }
  .badge.state-failed {
    color: var(--danger);
  }
  .badge.state-scheduled,
  .badge.state-sending {
    color: var(--link);
  }
  .badge.state-draft {
    background: var(--highlight);
    color: var(--warn);
  }
  details {
    margin-top: 8px;
    font-size: 13px;
    color: var(--muted);
  }
  ul {
    margin: 4px 0;
    padding-left: 20px;
  }
</style>
