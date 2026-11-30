<!--
  The bars so far, newest first, as photo tiles: each event's banner (else
  its photo) with the bar and the date over it. An event with no picture gets
  a tinted tile. A tile links to the bar's Yelp page, else its map. The first
  few show; the rest wait for "Show all".
-->
<script lang="ts">
  import { dayWithYear } from '../lib/dates';
  import type { Event } from '../lib/types';

  let { events, timeZone }: { events: Event[]; timeZone: string } = $props();

  const shown = 6;
  let all = $state(false);
  const visible = $derived(all ? events : events.slice(0, shown));
</script>

{#snippet tile(e: Event)}
  {@const image = e.banner ?? e.photo}
  {#if image}
    <img src={image.card} alt="" loading="lazy" />
  {:else}
    <span class="initial" aria-hidden="true">{e.title.trim().charAt(0).toUpperCase()}</span>
  {/if}
  <span class="cap">
    <span class="name">{e.title}</span>
    <span class="day mono">{dayWithYear(e.startsAt, timeZone) || e.when}{e.status === 'cancelled' ? ' · cancelled' : ''}</span>
  </span>
{/snippet}

<ul class="log">
  {#each visible as e (e.id)}
    {@const href = e.venue?.yelp || e.venue?.map}
    <li id="event-{e.id}" class:cancelled={e.status === 'cancelled'}>
      {#if href}
        <a {href} target="_blank" rel="noopener">{@render tile(e)}</a>
      {:else}
        <div>{@render tile(e)}</div>
      {/if}
    </li>
  {/each}
</ul>
{#if events.length > shown && !all}
  <button type="button" class="btn small more" onclick={() => (all = true)}>Show all {events.length}</button>
{/if}

<style>
  .log {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 8px;
    list-style: none;
    margin: 0;
    padding: 0;
  }
  li > :is(a, div) {
    position: relative;
    display: block;
    height: 104px;
    overflow: hidden;
    border-radius: 10px;
    /* No picture: a warm tint of the photo ground. */
    background: color-mix(in srgb, var(--accent) 30%, var(--photo-bg));
    color: var(--on-photo);
  }
  li > a:hover {
    text-decoration: none;
  }
  li > a:hover img {
    transform: scale(1.04);
  }
  img {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
  }
  .initial {
    position: absolute;
    right: 10px;
    top: 0;
    font-size: 64px;
    font-weight: 800;
    line-height: 1.1;
    opacity: 0.28;
  }
  .cap {
    position: absolute;
    inset: auto 0 0 0;
    display: flex;
    flex-direction: column;
    padding: 22px 10px 8px;
    background: linear-gradient(180deg, rgba(0, 0, 0, 0), rgba(0, 0, 0, 0.82));
    line-height: 1.2;
    overflow-wrap: anywhere;
  }
  .name {
    font-size: 15px;
    font-weight: 600;
  }
  .day {
    font-size: 11px;
  }
  .cancelled .name {
    text-decoration: line-through;
  }
  .more {
    align-self: flex-start;
  }
  @media (min-width: 520px) {
    .log {
      grid-template-columns: repeat(3, 1fr);
    }
  }
  @media (prefers-reduced-motion: no-preference) {
    img {
      transition: transform 0.25s;
    }
  }
</style>
