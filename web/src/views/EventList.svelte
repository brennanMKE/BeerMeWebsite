<!--
  Announced events after the next one: the day, the bar, and a link to add
  each to a calendar. A cancelled one stays listed, struck through.
-->
<script lang="ts">
  import { dayParts, shortTime } from '../lib/dates';
  import type { Event } from '../lib/types';

  let { events, timeZone }: { events: Event[]; timeZone: string } = $props();
</script>

<ul class="rows">
  {#each events as e (e.id)}
    {@const day = dayParts(e.startsAt, timeZone)}
    {@const cancelled = e.status === 'cancelled'}
    <li id="event-{e.id}" class:cancelled>
      <time class="date mono" datetime={e.startsAt}>
        {#if day}<span class="month">{day.month}</span>{' '}<span class="day">{day.day}</span>{/if}
      </time>
      <span class="what">
        <span class="title">
          {#if e.venue?.yelp || e.venue?.map}
            <a href={e.venue.yelp || e.venue.map} target="_blank" rel="noopener">{e.title}</a>
          {:else}
            {e.title}
          {/if}
        </span>
        <span class="sub">
          {day ? `${day.weekday} · ${shortTime(e.startsAt, timeZone)}` : e.when}{e.venue?.address ? ' · ' + e.venue.address : ''}
        </span>
      </span>
      {#if cancelled}
        <span class="pill">Cancelled</span>
      {:else}
        <a class="add" href={e.ics} aria-label="Add {e.title} to your calendar">Add</a>
      {/if}
    </li>
  {/each}
</ul>

<style>
  .rows {
    list-style: none;
    margin: 0;
    padding: 0;
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--surface);
  }
  li {
    display: grid;
    grid-template-columns: 46px minmax(0, 1fr) auto;
    gap: 12px;
    align-items: center;
    padding: 10px 14px 10px 12px;
    border-bottom: 1px solid var(--border);
  }
  li:last-child {
    border-bottom: none;
  }
  .date {
    display: flex;
    flex-direction: column;
    align-items: center;
    line-height: 1.05;
  }
  .month {
    font-size: 11px;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    color: var(--muted);
  }
  .day {
    font-size: 21px;
    font-weight: 700;
  }
  .what {
    display: flex;
    flex-direction: column;
    gap: 1px;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .title {
    font-weight: 600;
  }
  .title a {
    color: inherit;
  }
  .sub {
    font-size: 13px;
    color: var(--muted);
  }
  .add {
    font-size: 14px;
    font-weight: 600;
  }
  .pill {
    padding: 2px 9px;
    border: 1px solid currentColor;
    border-radius: 999px;
    color: var(--danger);
    font-size: 12px;
    font-weight: 600;
  }
  .cancelled .title,
  .cancelled .day {
    text-decoration: line-through;
    color: var(--muted);
  }
</style>
