<script lang="ts">
  import type { LocationPage } from '../lib/types';
  import EventList from './EventList.svelte';
  import NextEvent from './NextEvent.svelte';
  import ThemeToggle from './ThemeToggle.svelte';

  let { page }: { page: LocationPage } = $props();

  const location = $derived(page.location);
  // The banner and round photo follow the featured event, as the old page
  // did by hand, falling back to the location's own.
  const banner = $derived(page.featured?.banner ?? location.banner);
  const profile = $derived(page.featured?.photo ?? location.profile);
</script>

<div class="banner">
  {#if banner}<img src={banner.banner} alt={banner.alt} />{/if}
</div>
<main class="content">
  {#if profile}
    <img class="profile" src={profile.card} alt={profile.alt} />
  {:else}
    <div class="profile"></div>
  {/if}
  <h1>{location.name}</h1>
  <p>{location.description}</p>

  <nav class="feed-icons" aria-label="Subscribe and follow">
    <a href={location.feeds.webcal} title="Subscribe via iCal">
      <img class="mono" src="/images/ical.png" alt="iCal" />
    </a>
    <a href={location.feeds.rss} title="Subscribe via RSS">
      <img class="mono" src="/images/rss.png" alt="RSS" />
    </a>
    <a href={location.feeds.atom} title="Subscribe via Atom">
      <img class="mono" src="/images/atom.png" alt="Atom" />
    </a>
    {#if location.bluesky}
      <a href={location.bluesky} title="Follow on Bluesky">
        <img class="mono" src="/images/bluesky.png" alt="Bluesky" />
      </a>
    {/if}
    {#if location.mastodon}
      <a href={location.mastodon} title="Follow on Mastodon" rel="me">
        <img src="/images/mastodon.svg" alt="Mastodon" />
      </a>
    {/if}
  </nav>

  {#if page.next}
    <NextEvent event={page.next} />
  {:else}
    <p class="tba">The next one will be announced soon. Subscribe to the calendar so you don't miss it.</p>
  {/if}

  {#if page.upcoming.length > 0}
    <h2>Upcoming Events</h2>
    <EventList events={page.upcoming} />
  {/if}
  <h2>Past Events</h2>
  <EventList events={page.past} />
</main>
<footer class="footer"><a href="/admin">Organizers</a> · <ThemeToggle /></footer>

<style>
  .banner {
    width: 100%;
    height: 40vh;
    background: var(--placeholder);
  }
  .banner img {
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
  }
  .content {
    max-width: 600px;
    margin: 0 auto 40px;
    padding: 20px;
    background: var(--surface);
    box-shadow: var(--shadow-card);
    border-radius: 10px;
    box-sizing: border-box;
  }
  .profile {
    width: 150px;
    height: 150px;
    border-radius: 50%;
    border: 5px solid var(--surface);
    margin: -75px auto 20px;
    display: block;
    object-fit: cover;
    background: var(--sunken);
  }
  .feed-icons {
    display: flex;
    justify-content: center;
    gap: 15px;
    margin-top: 20px;
  }
  .feed-icons img {
    width: 40px;
    height: 40px;
  }
  /* The black icons turn light in the dark theme; Mastodon's keeps its
     brand colors. */
  .feed-icons .mono {
    filter: var(--mono-icon-filter);
  }
  .footer {
    margin: 0 auto 30px;
    font-size: 13px;
    color: var(--muted-3);
  }
  .footer a {
    color: var(--muted-3);
  }
  .tba {
    color: var(--muted);
    margin-top: 30px;
  }
</style>
