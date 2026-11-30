<!--
  How the event will look on the public page, live from the form: the banner
  and round photo that lead the page, the "Next up" card (the markup and
  styles of views/NextEvent.svelte; keep the two alike), and its line in the
  events list. The links work, so an organizer can try the map and Yelp links
  before publishing. "Add to calendar" is not a link here: a draft has no
  calendar file yet.
-->
<script lang="ts">
  import type { Status } from '../../lib/adminApi';
  import type { Preview } from '../../lib/adminEvents';

  let { preview, status }: { preview: Preview; status: Status | null } = $props();
</script>

<aside class="preview" aria-labelledby="preview-heading">
  <h3 id="preview-heading">On the public page</h3>
  <p class="muted note">
    {#if status === 'published'}
      As it will look once you save.
    {:else if status === 'cancelled'}
      Cancelled: the site lists it struck through, not as the next event.
    {:else}
      As it will look once published, while it is the next event.
    {/if}
  </p>

  <div class="page">
    <div class="banner">
      {#if preview.banner}
        <img src={preview.banner.card} alt={preview.banner.alt} />
      {:else}
        <span>The location's banner</span>
      {/if}
    </div>
    {#if preview.photo}
      <img class="profile" src={preview.photo.thumb} alt={preview.photo.alt} />
    {:else}
      <div class="profile"></div>
    {/if}

    <div class="next">
      <p class="eyebrow">Next up</p>
      <p class="heading">{preview.heading || 'The venue'}</p>
      <p class="when">
        {#if preview.date}{preview.date}{:else}<span class="blank">The date</span>{/if}<br />
        {#if preview.timeRange}{preview.timeRange}{:else}<span class="blank">The time</span>{/if}
      </p>
      {#if preview.address}
        <p class="where">
          {#if preview.map}
            <a href={preview.map} target="_blank" rel="noopener">{preview.address}</a>
          {:else}
            {preview.address}
          {/if}
        </p>
      {/if}
      {#if preview.notes}<p class="notes">{preview.notes}</p>{/if}
      <div class="actions">
        {#if preview.luma}
          <a class="pill primary" href={preview.luma} target="_blank" rel="noopener">RSVP on Luma</a>
        {/if}
        <span class="pill">Add to calendar</span>
        {#if preview.yelp}
          <a class="pill" href={preview.yelp} target="_blank" rel="noopener">Yelp</a>
        {/if}
        {#if preview.map}
          <a class="pill" href={preview.map} target="_blank" rel="noopener">Map</a>
        {/if}
      </div>
    </div>

    <p class="line">
      <span class="muted">In the events list:</span><br />
      <span class:struck={status === 'cancelled'}>
        {preview.listTitle || 'The venue'}, {preview.when || 'the date'}{status === 'cancelled' ? ' (cancelled)' : ''}
      </span>
    </p>
  </div>
</aside>

<style>
  h3 {
    margin: 0;
    font-size: 13px;
    text-transform: uppercase;
    letter-spacing: 0.06em;
    color: var(--muted-2);
  }
  .note {
    margin: 4px 0 10px;
    font-size: 13px;
  }
  /* A small copy of the location page, centred like the real one. */
  .page {
    overflow: hidden;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--surface);
    text-align: center;
  }
  .banner {
    display: flex;
    align-items: center;
    justify-content: center;
    height: 110px;
    background: var(--placeholder);
    color: var(--muted);
    font-size: 13px;
  }
  .banner img {
    display: block;
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
  .profile {
    display: block;
    width: 72px;
    height: 72px;
    margin: -36px auto 0;
    border: 4px solid var(--surface);
    border-radius: 50%;
    background: var(--sunken);
    object-fit: cover;
    position: relative;
  }
  .next {
    margin: 14px 14px 10px;
    padding: 16px;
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
  .heading {
    margin: 6px 0 10px;
    font-size: 1.5em;
    font-weight: bold;
    overflow-wrap: anywhere;
  }
  .when {
    font-size: 18px;
    margin: 0 0 8px;
  }
  .where,
  .notes {
    margin: 0 0 8px;
    overflow-wrap: anywhere;
  }
  .blank {
    color: var(--muted-4);
    font-style: italic;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 8px;
    margin-top: 14px;
  }
  .pill {
    display: inline-block;
    padding: 8px 14px;
    border: 1px solid var(--accent);
    border-radius: 6px;
    color: var(--link);
    font-size: 14px;
  }
  a.pill:hover {
    text-decoration: none;
    background: var(--highlight-blue);
  }
  .pill.primary {
    border-color: var(--primary-bg);
    background: var(--primary-bg);
    color: var(--on-primary);
  }
  a.pill.primary:hover {
    background: var(--primary-bg-hover);
  }
  .line {
    margin: 0;
    padding: 10px 14px 14px;
    font-size: 15px;
    overflow-wrap: anywhere;
  }
  .line .muted {
    font-size: 13px;
  }
  .struck {
    text-decoration: line-through;
    color: var(--muted-3);
  }
</style>
