<!--
  The events list. It leads with what an organizer comes here for once a
  month: what the public page shows as next and what that event still lacks,
  item by item, then one button to start next month from the last event.
  Every readiness line comes from data the server returns: the event's own
  fields, and its social posts when they load. Drafts can be published from
  their row.
-->
<script lang="ts">
  import { api, type AdminEvent } from '../../lib/adminApi';
  import { confirmCopy, daysUntil, doneMessage, missing, plan, readiness, relativeDay, shortDate } from '../../lib/adminEvents';
  import { postChecks, socialApi, type Post } from '../../lib/social';
  import { ask, flash } from './dialog.svelte';
  import { link, navigate } from './router.svelte';

  let { slug }: { slug: string } = $props();
  let events = $state<AdminEvent[] | null>(null);
  let loadError = $state('');
  let error = $state('');
  let busy = $state(false);
  let allPast = $state(false);
  const pastShown = 6;

  function load() {
    loadError = '';
    api.events(slug).then((e) => (events = e), (e) => (loadError = e.message));
  }
  $effect(load);

  const p = $derived(events ? plan(events) : null);
  const past = $derived(p ? (allPast ? p.past : p.past.slice(0, pastShown)) : []);

  // The location's zone, for when a post goes out; and the next event's
  // posts. Either can fail to load: the lines that need them are then left
  // out, never guessed.
  let timeZone = $state('');
  let posts = $state<{ id: string; items: Post[] } | null>(null);
  $effect(() => {
    api.location(slug).then((l) => (timeZone = l.timeZone), () => {});
  });
  const nextId = $derived(p?.next?.id ?? '');
  $effect(() => {
    const id = nextId;
    if (!id) return;
    socialApi.posts(id).then((items) => (posts = { id, items }), () => {});
  });
  const social = $derived(posts && posts.id === nextId && timeZone ? postChecks(posts.items, timeZone) : []);
  const lacks = (e: AdminEvent) => {
    const m = missing(e);
    return m.length ? 'Still needs ' + m.join(', ').replace(/, ([^,]*)$/, ' and $1') + '.' : '';
  };
  const until = (e: AdminEvent) => {
    const d = daysUntil(e.date);
    return d === null ? '' : relativeDay(d);
  };

  async function publish(e: AdminEvent) {
    const question = confirmCopy('publish', e);
    if (busy || (question && !(await ask(question)))) return;
    busy = true;
    error = '';
    try {
      const result = await api.act(e.id, 'publish');
      flash(doneMessage('publish', result));
      events = await api.events(slug);
    } catch (err) {
      error = err instanceof Error ? err.message : String(err);
    } finally {
      busy = false;
    }
  }

  /** Starts next month's draft from an event and opens it. */
  async function copy(e: AdminEvent) {
    if (busy) return;
    busy = true;
    error = '';
    try {
      const result = await api.act(e.id, 'duplicate');
      flash(doneMessage('duplicate', result));
      navigate(`/admin/events/${result.id}`);
    } catch (err) {
      error = err instanceof Error ? err.message : String(err);
    } finally {
      busy = false;
    }
  }
</script>

{#snippet table(label: string, list: AdminEvent[])}
  <div class="table-wrap">
    <table class="rows" aria-label={label}>
      <thead>
        <tr><th scope="col">Date</th><th scope="col">Event</th><th scope="col">Status</th></tr>
      </thead>
      <tbody>
        {#each list as e (e.id)}
          <tr>
            <td class="date mono">{shortDate(e.date)}</td>
            <td class="event">
              <a href="/admin/events/{e.id}" onclick={link}>
                {#if e.banner}<img src={e.banner} alt="" />{:else}<span class="noimg"></span>{/if}
                <span class="text">
                  <span class="title">{e.title}</span>
                  <span class="muted">{e.when}{e.venue && e.venue.name !== e.title ? ' · ' + e.venue.name : ''}</span>
                </span>
              </a>
            </td>
            <td class="status">
              <span class="badge {e.status}">{e.status}</span>
              {#if e.status === 'draft'}
                <button type="button" class="button go small" disabled={busy} onclick={() => publish(e)}>
                  Publish…<span class="sr"> {e.title}, {e.when}</span>
                </button>
              {/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{/snippet}

<div class="head">
  <h2>Events</h2>
  <a class="button primary" href="/admin/events/new" onclick={link}>New event</a>
</div>

{#if loadError}
  <p class="error" role="alert">{loadError}</p>
  <button type="button" class="button" onclick={load}>Try again</button>
{:else if !p}
  <p class="muted" role="status">Loading events…</p>
{:else if events?.length === 0}
  <div class="empty">
    <p><strong>No events yet.</strong></p>
    <p class="muted">Add the first one. It starts as a draft; nothing is public until you publish it.</p>
    <a class="button primary" href="/admin/events/new" onclick={link}>New event</a>
  </div>
{:else}
  {#if error}<p class="error" role="alert">{error}</p>{/if}

  <section class="next" class:none={!p.next} aria-labelledby="next-label">
    {#if p.next}
      {@const e = p.next}
      <div class="next-body">
        {#if e.banner}<img src={e.banner} alt="" />{/if}
        <div class="text">
          <p class="eyebrow" id="next-label">Next on the site{until(e) ? ' · ' + until(e) : ''}</p>
          <a class="next-title" href="/admin/events/{e.id}" onclick={link}>{e.title}</a>
          <span class="mono">{e.when}</span>
          {#if lacks(e)}<span class="warn small">{lacks(e)}</span>{/if}
        </div>
        <div class="row">
          <a class="button primary small" href="/admin/events/{e.id}" onclick={link}>Edit</a>
          <a class="button small" href={e.url} target="_blank" rel="noopener">View on the site</a>
        </div>
      </div>
      <ul class="checks" aria-label="What the public page has for {e.title}">
        {#each readiness(e) as c (c.label)}
          <li>
            <span class="k">{c.label}</span>
            <span class="d">{c.detail}</span>
            <span class="badge {c.state}">{c.state}</span>
          </li>
        {/each}
        {#each social as c (c.label)}
          <li>
            <span class="k">{c.label}</span>
            <span class="d">{c.detail}</span>
            <span class="badge post-{c.state}">{c.state}</span>
          </li>
        {/each}
      </ul>
    {:else}
      <div class="nothing">
        <p class="eyebrow" id="next-label">Next on the site</p>
        <p><strong>Nothing is announced.</strong> The public page says the next one is to be announced.</p>
        {#if p.drafts.length > 0}
          <p class="muted">
            {p.drafts.length === 1 ? 'There is a draft' : `There are ${p.drafts.length} drafts`} below, ready to finish and publish.
          </p>
        {/if}
      </div>
    {/if}
  </section>

  {#if p.latest && p.drafts.length === 0}
    <div class="plan">
      <p class="muted">
        Next month: copy <strong>{p.latest.title}</strong> ({p.latest.when}) to the same weekday a month later, as a draft, then choose the bar.
      </p>
      <button type="button" class="button" disabled={busy} onclick={() => p.latest && copy(p.latest)}>Plan next month</button>
    </div>
  {/if}

  {#if p.drafts.length > 0}
    <h3>Drafts</h3>
    {@render table('Drafts', p.drafts)}
  {/if}

  {#if p.upcoming.length > 0}
    <h3>Also coming up</h3>
    {@render table('Also coming up', p.upcoming)}
  {/if}

  {#if p.past.length > 0}
    <h3>Past</h3>
    {@render table('Past', past)}
    {#if p.past.length > pastShown && !allPast}
      <button type="button" class="button small more" onclick={() => (allPast = true)}>
        Show all {p.past.length} past events
      </button>
    {/if}
  {/if}
{/if}

<style>
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
  }
  h2 {
    margin: 0;
    font-size: 22px;
  }
  h3 {
    margin: 22px 0 8px;
    font-size: 12px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.1em;
    color: var(--muted);
  }
  .empty {
    margin: 16px 0 8px;
    padding: 28px 16px;
    border: 1px dashed var(--input-border);
    border-radius: 12px;
    background: var(--surface);
    text-align: center;
  }
  .empty p {
    margin: 0 0 10px;
  }
  .next {
    margin: 14px 0 0;
    overflow: hidden;
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--surface);
  }
  .eyebrow {
    margin: 0 0 2px;
    text-transform: uppercase;
    letter-spacing: 0.1em;
    font-size: 12px;
    font-weight: 600;
    color: var(--muted);
  }
  .next-body {
    display: flex;
    flex-wrap: wrap;
    gap: 14px;
    align-items: center;
    padding: 14px 16px;
  }
  .next-body img {
    width: 104px;
    height: 66px;
    flex: none;
    border-radius: 8px;
    object-fit: cover;
    background: var(--sunken);
  }
  .next-body .text {
    flex: 1 1 220px;
  }
  .next-title {
    font-size: 22px;
    font-weight: 700;
    line-height: 1.2;
    overflow-wrap: anywhere;
  }
  .small {
    font-size: 13px;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .checks {
    list-style: none;
    margin: 0;
    padding: 0;
    border-top: 1px solid var(--border);
  }
  .checks li {
    display: grid;
    grid-template-columns: minmax(0, 120px) minmax(0, 1fr) auto;
    gap: 12px;
    align-items: center;
    padding: 9px 16px;
    border-bottom: 1px solid var(--border);
    font-size: 14px;
  }
  .checks li:last-child {
    border-bottom: none;
  }
  .k {
    font-weight: 600;
  }
  .d {
    color: var(--muted);
    overflow-wrap: anywhere;
  }
  .badge.post-sent {
    color: var(--success);
  }
  .badge.post-scheduled {
    color: var(--link);
  }
  .badge.post-draft {
    background: var(--highlight);
    color: var(--warn);
  }
  .badge.post-failed {
    color: var(--danger);
  }
  .nothing {
    padding: 14px 16px;
  }
  .nothing p {
    margin: 0 0 6px;
  }
  .nothing p:last-child {
    margin-bottom: 0;
  }
  .plan {
    display: flex;
    align-items: center;
    gap: 12px;
    margin-top: 12px;
  }
  .plan p {
    flex: 1;
    margin: 0;
  }
  .plan .button {
    flex: none;
  }
  .table-wrap {
    overflow-x: auto;
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--surface);
  }
  .rows {
    width: 100%;
    border-collapse: collapse;
    font-size: 14px;
  }
  th,
  td {
    padding: 8px 14px;
    border-bottom: 1px solid var(--border);
    text-align: left;
    vertical-align: middle;
  }
  tbody tr:last-child td {
    border-bottom: none;
  }
  th {
    font-size: 12px;
    font-weight: 600;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    color: var(--muted);
  }
  tbody tr:hover {
    background: var(--sunken);
  }
  .date {
    width: 1%;
    white-space: nowrap;
  }
  .event a {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
    color: inherit;
  }
  .event a:hover {
    text-decoration: none;
  }
  .event a:hover .title {
    text-decoration: underline;
  }
  .rows img,
  .noimg {
    width: 56px;
    height: 36px;
    object-fit: cover;
    border-radius: 6px;
    background: var(--sunken);
    flex: none;
  }
  .text {
    display: flex;
    flex-direction: column;
    min-width: 0;
    gap: 2px;
  }
  .title {
    font-weight: 600;
    color: var(--link);
    overflow-wrap: anywhere;
  }
  .rows .muted {
    font-size: 13px;
  }
  .status {
    width: 1%;
    white-space: nowrap;
  }
  .status .button {
    margin-left: 6px;
  }
  .more {
    margin-top: 12px;
  }
  .sr {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
    white-space: nowrap;
  }
  @media (max-width: 520px) {
    .plan {
      flex-direction: column;
      align-items: flex-start;
    }
    .next-body img {
      width: 84px;
      height: 56px;
    }
    .checks li {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .checks .d {
      grid-column: 1 / -1;
      grid-row: 2;
    }
    th,
    td {
      padding: 8px 10px;
    }
    .rows img,
    .noimg {
      display: none;
    }
  }
</style>
