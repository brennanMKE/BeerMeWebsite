<!--
  A location's page. The first screen is the answer: which bar, which day and
  how soon, over that bar's photo, with the way to put it in a calendar. Then
  what comes after, the calendar subscription, and the bars so far.
-->
<script lang="ts">
  import { countdown, shortDay } from '../lib/dates';
  import type { LocationPage } from '../lib/types';
  import EventList from './EventList.svelte';
  import NextEvent from './NextEvent.svelte';
  import PastLog from './PastLog.svelte';
  import ThemeToggle from './ThemeToggle.svelte';

  let { page }: { page: LocationPage } = $props();

  const location = $derived(page.location);
  const next = $derived(page.next);
  // The photo and round picture follow the featured event (the next one,
  // else the latest), falling back to the location's own.
  const banner = $derived(page.featured?.banner ?? location.banner);
  const profile = $derived(page.featured?.photo ?? location.profile);
  const soon = $derived(next ? countdown(next.startsAt, next.endsAt, location.timeZone) : '');
  const later = $derived(page.upcoming.filter((e) => e.id !== next?.id));
  const last = $derived(page.past.find((e) => e.status !== 'cancelled') ?? null);
  const lastDay = $derived(last ? shortDay(last.startsAt, location.timeZone).replace(/^\w+, /, '') : '');
</script>

{#snippet feeds()}
  <a href={location.feeds.rss}>RSS</a>
  <a href={location.feeds.atom}>Atom</a>
  {#if location.bluesky}<a href={location.bluesky}>Bluesky</a>{/if}
  {#if location.mastodon}<a href={location.mastodon} rel="me">Mastodon</a>{/if}
{/snippet}

<div class="page">
  <header class="hero">
    {#if banner}<img class="photo" src={banner.banner} alt={banner.alt} />{/if}
    <div class="scrim"></div>
    <div class="who">
      {#if profile}<img src={profile.thumb} alt="" />{/if}
      <h1>{location.name}</h1>
    </div>
    <div class="answer" aria-labelledby="next-heading">
      {#if next}
        <p class="eyebrow mono">
          {#if soon}<strong class="soon">{soon}</strong>{/if}
          <span>Next up</span>
        </p>
        <h2 id="next-heading">{next.venue?.name ?? next.title}</h2>
        <p class="when mono">{shortDay(next.startsAt, location.timeZone) || next.date} · {next.timeRange}</p>
      {:else}
        <p class="eyebrow mono"><span>Next up</span></p>
        <h2 id="next-heading" class="tba">To be announced</h2>
        {#if last}<p class="last">Last time: {last.venue?.name ?? last.title}{lastDay ? ', ' + lastDay : ''}</p>{/if}
      {/if}
    </div>
  </header>

  {#if next}
    <NextEvent event={next} />
  {:else}
    <section class="sheet" aria-label="Subscribe">
      <p>The next one will be announced soon. Subscribe to the calendar so you don't miss it.</p>
      <a class="btn primary wide" href={location.feeds.webcal}>Subscribe to the calendar</a>
      <p class="links">{@render feeds()}</p>
    </section>
  {/if}

  <main>
    {#if later.length > 0}
      <section aria-labelledby="later-heading">
        <h2 class="label" id="later-heading">{next ? 'After that' : 'Upcoming'}</h2>
        <EventList events={later} timeZone={location.timeZone} />
      </section>
    {/if}

    {#if next}
      <section class="subscribe" aria-labelledby="subscribe-heading">
        <h2 id="subscribe-heading">Get every month in your calendar</h2>
        <p class="links">
          <a class="btn primary small" href={location.feeds.webcal}>Subscribe</a>
          {@render feeds()}
        </p>
      </section>
    {/if}

    {#if page.past.length > 0}
      <section aria-labelledby="past-heading">
        <h2 class="label" id="past-heading">Where we've been <span class="count">· {page.past.length}</span></h2>
        <PastLog events={page.past} timeZone={location.timeZone} />
      </section>
    {/if}

    <p class="about">{location.description}</p>
  </main>

  <footer class="footer"><a href="/admin">Organizers</a><ThemeToggle /></footer>
</div>

<style>
  .page {
    max-width: 600px;
    margin: 0 auto;
  }
  .hero {
    position: relative;
    height: clamp(260px, 46vh, 340px);
    overflow: hidden;
    background: var(--photo-bg);
    color: var(--on-photo);
  }
  .photo {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
  }
  .scrim {
    position: absolute;
    inset: 0;
    background: var(--scrim);
  }
  .who {
    position: absolute;
    left: 16px;
    top: 14px;
    right: 16px;
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .who img {
    width: 32px;
    height: 32px;
    border: 2px solid var(--on-photo);
    border-radius: 50%;
    object-fit: cover;
    flex: none;
  }
  h1 {
    margin: 0;
    font-size: 15px;
    font-weight: 600;
  }
  .answer {
    position: absolute;
    left: 16px;
    right: 16px;
    bottom: 16px;
  }
  .eyebrow {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin: 0 0 6px;
    font-size: 12px;
    letter-spacing: 0.1em;
    text-transform: uppercase;
  }
  .soon {
    padding: 2px 7px;
    border-radius: 4px;
    background: var(--accent);
    color: var(--on-accent);
    font-weight: 600;
  }
  .answer h2 {
    margin: 0;
    font-size: clamp(34px, 11vw, 46px);
    font-weight: 800;
    line-height: 1;
    letter-spacing: -0.02em;
    overflow-wrap: anywhere;
    text-wrap: balance;
  }
  .answer h2.tba {
    font-size: clamp(28px, 9vw, 36px);
  }
  .when {
    margin: 8px 0 0;
    font-size: 17px;
    font-weight: 600;
  }
  .last {
    margin: 8px 0 0;
    font-size: 15px;
  }
  .sheet {
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 16px;
    border-bottom: 1px solid var(--border);
    background: var(--surface);
  }
  .sheet p {
    margin: 0;
  }
  .wide {
    display: block;
  }
  .links {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 16px;
    margin: 0;
    font-size: 14px;
  }
  main {
    display: flex;
    flex-direction: column;
    gap: 24px;
    padding: 22px 16px 0;
  }
  section {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .label {
    margin: 0;
    font-size: 12px;
    font-weight: 600;
    letter-spacing: 0.1em;
    text-transform: uppercase;
    color: var(--muted);
  }
  .count {
    font-weight: 400;
  }
  .subscribe {
    padding: 14px;
    border-radius: 12px;
    background: var(--highlight);
  }
  .subscribe h2 {
    margin: 0;
    font-size: 16px;
    font-weight: 600;
  }
  .about {
    margin: 0;
    font-size: 14px;
    color: var(--muted);
  }
  .footer {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 20px 16px 28px;
    font-size: 13px;
  }
  .footer a {
    color: var(--muted);
    text-decoration: underline;
  }
  /* With room around it, the page is a column and the photo a card on it. */
  @media (min-width: 640px) {
    .page {
      padding-top: 24px;
    }
    .hero {
      height: 340px;
      border-radius: 14px 14px 0 0;
    }
    .sheet {
      border: 1px solid var(--border);
      border-top: none;
      border-radius: 0 0 14px 14px;
    }
    main {
      padding-left: 0;
      padding-right: 0;
    }
    .footer {
      padding-left: 0;
      padding-right: 0;
    }
  }
</style>
