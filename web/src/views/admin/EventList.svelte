<!--
  The events list. It leads with what an organizer comes here for once a
  month: what the public page shows as next, whether anything is announced
  at all, and one button to start next month from the last event. Drafts can
  be published from their row.
-->
<script lang="ts">
  import { api, type AdminEvent } from '../../lib/adminApi';
  import { confirmCopy, daysUntil, doneMessage, missing, plan, relativeDay } from '../../lib/adminEvents';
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

{#snippet row(e: AdminEvent)}
  <li>
    <a href="/admin/events/{e.id}" onclick={link}>
      {#if e.banner}<img src={e.banner} alt="" />{:else}<span class="noimg"></span>{/if}
      <span class="text">
        <span class="title">{e.title}</span>
        <span class="muted">{e.when}{e.venue && e.venue.name !== e.title ? ' · ' + e.venue.name : ''}</span>
      </span>
      <span class="badge {e.status}">{e.status}</span>
    </a>
    {#if e.status === 'draft'}
      <button type="button" class="button go small" disabled={busy} onclick={() => publish(e)}>
        Publish…<span class="sr"> {e.title}, {e.when}</span>
      </button>
    {/if}
  </li>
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
    <p class="eyebrow" id="next-label">Next on the site</p>
    {#if p.next}
      {@const e = p.next}
      <div class="next-body">
        {#if e.banner}<img src={e.banner} alt="" />{/if}
        <div class="text">
          <a class="next-title" href="/admin/events/{e.id}" onclick={link}>{e.title}</a>
          <span>{e.when} · {until(e)}</span>
          {#if e.venue?.address}<span class="muted">{e.venue.address}</span>{/if}
          {#if lacks(e)}<span class="warn small">{lacks(e)}</span>{/if}
        </div>
      </div>
      <div class="row">
        <a class="button small" href="/admin/events/{e.id}" onclick={link}>Edit</a>
        <a class="button small" href={e.url} target="_blank" rel="noopener">View on the site</a>
      </div>
    {:else}
      <p class="nothing"><strong>Nothing is announced.</strong> The public page says the next one will be announced soon.</p>
      {#if p.drafts.length > 0}
        <p class="muted">
          {p.drafts.length === 1 ? 'There is a draft' : `There are ${p.drafts.length} drafts`} below, ready to finish and publish.
        </p>
      {/if}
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
    <ul class="rows">
      {#each p.drafts as e (e.id)}{@render row(e)}{/each}
    </ul>
  {/if}
  {#if p.upcoming.length > 0}
    <h3>Also coming up</h3>
    <ul class="rows">
      {#each p.upcoming as e (e.id)}{@render row(e)}{/each}
    </ul>
  {/if}
  {#if p.past.length > 0}
    <h3>Past</h3>
    <ul class="rows">
      {#each past as e (e.id)}{@render row(e)}{/each}
    </ul>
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
  }
  h3 {
    margin: 22px 0 6px;
    font-size: 13px;
    text-transform: uppercase;
    letter-spacing: 0.06em;
    color: var(--muted);
  }
  .empty {
    margin: 24px 0 8px;
    padding: 24px 16px;
    border: 1px dashed var(--dashed-border);
    border-radius: 10px;
    text-align: center;
  }
  .empty p {
    margin: 0 0 10px;
  }
  /* The public "Next up" card's colours, so it reads as the same thing. */
  .next {
    margin: 16px 0 0;
    padding: 14px 16px;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--highlight-warm);
  }
  .next.none {
    background: var(--empty-bg);
  }
  .eyebrow {
    margin: 0 0 8px;
    text-transform: uppercase;
    letter-spacing: 0.08em;
    font-size: 12px;
    font-weight: bold;
    color: var(--warn);
  }
  .next-body {
    display: flex;
    gap: 14px;
    align-items: flex-start;
  }
  .next-body img {
    width: 120px;
    height: 76px;
    flex: none;
    border-radius: 6px;
    object-fit: cover;
    background: var(--sunken);
  }
  .next-title {
    font-size: 22px;
    font-weight: bold;
    overflow-wrap: anywhere;
  }
  .small {
    font-size: 13px;
  }
  .nothing {
    margin: 0 0 6px;
  }
  .next .muted {
    margin: 0;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: 12px;
  }
  .plan {
    display: flex;
    align-items: center;
    gap: 12px;
    margin-top: 12px;
    padding: 10px 16px;
    border: 1px solid var(--border);
    border-radius: 10px;
  }
  .plan p {
    flex: 1;
    margin: 0;
  }
  .plan .button {
    flex: none;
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
    border-bottom: 1px solid var(--divider);
  }
  .rows li a {
    display: flex;
    flex: 1;
    min-width: 0;
    align-items: center;
    gap: 12px;
    padding: 8px 6px;
    color: inherit;
  }
  .rows li a:hover {
    background: var(--row-hover);
    text-decoration: none;
  }
  .rows img,
  .noimg {
    width: 64px;
    height: 40px;
    object-fit: cover;
    border-radius: 4px;
    background: var(--sunken);
    flex: none;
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
  @media (max-width: 480px) {
    .plan {
      flex-direction: column;
      align-items: flex-start;
    }
    .next-body img {
      width: 84px;
      height: 56px;
    }
  }
</style>
