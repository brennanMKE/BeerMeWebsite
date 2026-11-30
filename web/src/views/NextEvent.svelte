<!--
  The next event's details, under the photo that names it (Location.svelte):
  where it is, any notes, and what to do about it. With a Luma link, RSVP is
  the main button and the calendar comes second; without one, the calendar
  leads. The organizers' preview copies this (admin/EventPreview.svelte);
  keep the two alike.
-->
<script lang="ts">
  import type { Event } from '../lib/types';

  let { event }: { event: Event } = $props();
</script>

<section class="sheet" id="event-{event.id}" aria-label="Where and how to join">
  {#if event.venue?.address}
    <p class="where">
      {#if event.venue.map}
        <a href={event.venue.map} target="_blank" rel="noopener">{event.venue.address}</a>
      {:else}
        {event.venue.address}
      {/if}
    </p>
  {/if}
  {#if event.notes}<p class="notes">{event.notes}</p>{/if}
  <div class="actions">
    {#if event.luma}
      <a class="btn primary" href={event.luma} target="_blank" rel="noopener">RSVP on Luma</a>
    {/if}
    <a class="btn" class:primary={!event.luma} href={event.ics}>Add to calendar</a>
    {#if event.venue?.yelp}
      <a class="btn" href={event.venue.yelp} target="_blank" rel="noopener">Yelp</a>
    {/if}
    {#if event.venue?.map}
      <a class="btn" href={event.venue.map} target="_blank" rel="noopener">Map</a>
    {/if}
  </div>
</section>

<style>
  .sheet {
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 16px;
    border-bottom: 1px solid var(--border);
    background: var(--surface);
  }
  p {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .where {
    font-size: 16px;
  }
  .notes {
    color: var(--muted);
    white-space: pre-line;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .primary {
    flex: 1 1 170px;
  }
  @media (min-width: 640px) {
    .sheet {
      border: 1px solid var(--border);
      border-top: none;
      border-radius: 0 0 14px 14px;
    }
  }
</style>
