<script lang="ts">
  import type { Event } from '../lib/types';

  let { events }: { events: Event[] } = $props();
</script>

<ul class="events">
  {#each events as e (e.id)}
    <li id="event-{e.id}" class:cancelled={e.status === 'cancelled'}>
      {#if e.venue?.yelp || e.venue?.map}
        <a href={e.venue.yelp || e.venue.map} target="_blank" rel="noopener">{e.title}</a>,
      {:else}
        {e.title},
      {/if}
      {e.when}{#if e.status === 'cancelled'}&nbsp;(cancelled){/if}
    </li>
  {/each}
</ul>

<style>
  .cancelled a,
  .cancelled {
    text-decoration: line-through;
    color: var(--muted-3);
  }
</style>
