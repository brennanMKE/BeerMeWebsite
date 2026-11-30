<script lang="ts">
  import { api, groupEvents, type AdminEvent } from '../../lib/adminApi';
  import { link } from './router.svelte';

  let { slug }: { slug: string } = $props();
  let events = $state<AdminEvent[] | null>(null);
  let error = $state('');

  $effect(() => {
    api.events(slug).then((e) => (events = e), (e) => (error = e.message));
  });
  const groups = $derived(events ? groupEvents(events) : null);
</script>

<div class="head">
  <h2>Events</h2>
  <a class="button primary" href="/admin/events/new" onclick={link}>New event</a>
</div>

{#if error}
  <p class="error">{error}</p>
{:else if !groups}
  <p class="muted">Loading…</p>
{:else}
  {#each [['Drafts', groups.drafts], ['Upcoming', groups.upcoming], ['Past', groups.past]] as [label, list] (label)}
    {#if (list as AdminEvent[]).length > 0}
      <h3>{label}</h3>
      <ul class="events">
        {#each list as AdminEvent[] as e (e.id)}
          <li>
            <a href="/admin/events/{e.id}" onclick={link}>
              {#if e.banner}<img src={e.banner} alt="" />{:else}<span class="noimg"></span>{/if}
              <span class="text">
                <span class="title">{e.title}</span>
                <span class="muted">{e.when}{e.venue && e.venue.name !== e.title ? ' · ' + e.venue.name : ''}</span>
              </span>
              <span class="status {e.status}">{e.status}</span>
            </a>
          </li>
        {/each}
      </ul>
    {/if}
  {/each}
{/if}

<style>
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }
  h2 {
    margin: 0;
  }
  h3 {
    margin: 22px 0 6px;
    font-size: 13px;
    text-transform: uppercase;
    letter-spacing: 0.06em;
    color: #777;
  }
  .events {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .events li a {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 8px 6px;
    border-bottom: 1px solid #eee;
    color: inherit;
  }
  .events li a:hover {
    background: #f6f9ff;
    text-decoration: none;
  }
  img,
  .noimg {
    width: 64px;
    height: 40px;
    object-fit: cover;
    border-radius: 4px;
    background: #eee;
    flex: none;
  }
  .text {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-width: 0;
  }
  .title {
    font-weight: bold;
  }
  .muted {
    color: #666;
    font-size: 14px;
  }
  .status {
    font-size: 12px;
    padding: 2px 8px;
    border-radius: 999px;
    background: #eee;
    color: #555;
  }
  .status.published {
    background: #e3f6e8;
    color: #1d6b34;
  }
  .status.cancelled {
    background: #fde8e8;
    color: #9b1c1c;
  }
  .status.draft {
    background: #fff3d6;
    color: #8a5a00;
  }
  .error {
    color: #9b1c1c;
  }
</style>
