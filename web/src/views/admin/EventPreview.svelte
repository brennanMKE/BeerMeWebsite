<!--
  How the event will look on the public page, live from the form: the photo
  with the venue and the day over it, then the address and buttons (the
  markup and styles of views/Location.svelte and views/NextEvent.svelte; keep
  them alike), and its line in the feeds. The links work, so an organizer can
  try the map and Yelp links before publishing. "Add to calendar" is not a
  link here: a draft has no calendar file yet.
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
    <div class="hero">
      {#if preview.banner}
        <img class="photo" src={preview.banner.card} alt={preview.banner.alt} />
      {:else}
        <span class="nobanner">The location's banner</span>
      {/if}
      <div class="scrim"></div>
      {#if preview.photo}<img class="profile" src={preview.photo.thumb} alt={preview.photo.alt} />{/if}
      <div class="answer">
        <p class="eyebrow mono">Next up</p>
        <p class="heading">{preview.heading || 'The venue'}</p>
        <p class="when mono">
          {#if preview.day}{preview.day}{:else}<span class="blank">The date</span>{/if}
          ·
          {#if preview.timeRange}{preview.timeRange}{:else}<span class="blank">the time</span>{/if}
        </p>
      </div>
    </div>

    <div class="sheet">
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
        <span class="pill" class:primary={!preview.luma}>Add to calendar</span>
        {#if preview.yelp}
          <a class="pill" href={preview.yelp} target="_blank" rel="noopener">Yelp</a>
        {/if}
        {#if preview.map}
          <a class="pill" href={preview.map} target="_blank" rel="noopener">Map</a>
        {/if}
      </div>
    </div>

    <p class="line">
      <span class="muted">In the feeds and lists:</span><br />
      <span class:struck={status === 'cancelled'}>
        {preview.listTitle || 'The venue'}, {preview.when || 'the date'}{status === 'cancelled' ? ' (cancelled)' : ''}
      </span>
    </p>
  </div>
</aside>

<style>
  h3 {
    margin: 0;
    font-size: 12px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.1em;
    color: var(--muted);
  }
  .note {
    margin: 4px 0 10px;
    font-size: 13px;
  }
  /* A small copy of the location page. */
  .page {
    overflow: hidden;
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--surface);
  }
  .hero {
    position: relative;
    height: 190px;
    background: var(--photo-bg);
    color: var(--on-photo);
  }
  .photo {
    position: absolute;
    inset: 0;
    display: block;
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
  .nobanner {
    position: absolute;
    right: 12px;
    top: 14px;
    font-size: 12px;
    opacity: 0.8;
  }
  .scrim {
    position: absolute;
    inset: 0;
    background: var(--scrim);
  }
  .profile {
    position: absolute;
    left: 12px;
    top: 10px;
    width: 28px;
    height: 28px;
    border: 2px solid var(--on-photo);
    border-radius: 50%;
    object-fit: cover;
  }
  .answer {
    position: absolute;
    left: 12px;
    right: 12px;
    bottom: 12px;
  }
  .eyebrow {
    margin: 0 0 4px;
    text-transform: uppercase;
    letter-spacing: 0.1em;
    font-size: 11px;
  }
  .heading {
    margin: 0;
    font-size: 28px;
    font-weight: 800;
    line-height: 1.05;
    letter-spacing: -0.02em;
    overflow-wrap: anywhere;
  }
  .when {
    margin: 6px 0 0;
    font-size: 14px;
    font-weight: 600;
  }
  .blank {
    font-style: italic;
    font-weight: 400;
    opacity: 0.85;
  }
  .sheet {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 12px;
    border-bottom: 1px solid var(--border);
  }
  .where,
  .notes {
    margin: 0;
    font-size: 14px;
    overflow-wrap: anywhere;
  }
  .notes {
    color: var(--muted);
    white-space: pre-line;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .pill {
    display: inline-block;
    padding: 8px 12px;
    border: 1px solid var(--border);
    border-radius: 8px;
    color: var(--text);
    font-size: 13px;
    font-weight: 600;
    text-align: center;
  }
  a.pill:hover {
    text-decoration: none;
    background: var(--sunken);
  }
  .pill.primary {
    flex: 1 1 120px;
    border-color: var(--accent);
    background: var(--accent);
    color: var(--on-accent);
  }
  a.pill.primary:hover {
    border-color: var(--accent-hover);
    background: var(--accent-hover);
  }
  .line {
    margin: 0;
    padding: 10px 12px 12px;
    font-size: 14px;
    overflow-wrap: anywhere;
  }
  .line .muted {
    font-size: 13px;
  }
  .struck {
    text-decoration: line-through;
    color: var(--muted);
  }
</style>
