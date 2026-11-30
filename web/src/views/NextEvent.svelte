<script lang="ts">
  import type { Event } from '../lib/types';

  let { event }: { event: Event } = $props();
</script>

<section class="next" id="event-{event.id}" aria-labelledby="next-heading">
  <p class="eyebrow" id="next-heading">Next up</p>
  <h2>{event.venue?.name ?? event.title}</h2>
  <p class="when">{event.date}<br />{event.timeRange}</p>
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
      <a class="button primary" href={event.luma} target="_blank" rel="noopener">RSVP on Luma</a>
    {/if}
    <a class="button" href={event.ics}>Add to calendar</a>
    {#if event.venue?.yelp}
      <a class="button" href={event.venue.yelp} target="_blank" rel="noopener">Yelp</a>
    {/if}
    {#if event.venue?.map}
      <a class="button" href={event.venue.map} target="_blank" rel="noopener">Map</a>
    {/if}
  </div>
</section>

<style>
  .next {
    margin: 30px auto 10px;
    padding: 20px;
    max-width: 420px;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--highlight-warm);
  }
  .eyebrow {
    margin: 0;
    text-transform: uppercase;
    letter-spacing: 0.08em;
    font-size: 12px;
    font-weight: bold;
    color: var(--eyebrow);
  }
  h2 {
    margin: 6px 0 10px;
  }
  .when {
    font-size: 18px;
    margin: 0 0 8px;
  }
  .where,
  .notes {
    margin: 0 0 8px;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 8px;
    margin-top: 14px;
  }
  .button {
    display: inline-block;
    padding: 8px 14px;
    border: 1px solid var(--accent);
    border-radius: 6px;
    font-size: 14px;
  }
  .button:hover {
    text-decoration: none;
    background: var(--highlight-blue);
  }
  .button.primary {
    border-color: var(--primary-bg);
    background: var(--primary-bg);
    color: var(--on-primary);
  }
  .button.primary:hover {
    background: var(--primary-bg-hover);
  }
</style>
