<script lang="ts">
  import {
    api, formFrom, formProblem, ApiError,
    type Action, type AdminEvent, type ChapterInfo, type EventInput, type ImageInfo, type VenueInfo,
  } from '../../lib/adminApi';
  import ImagePicker from './ImagePicker.svelte';
  import { link, navigate } from './router.svelte';

  let { slug, id }: { slug: string; id: string | null } = $props();

  let chapter = $state<ChapterInfo | null>(null);
  let venues = $state<VenueInfo[]>([]);
  let images = $state<ImageInfo[]>([]);
  let event = $state<AdminEvent | null>(null);
  let form = $state<EventInput | null>(null);
  let venueChoice = $state(''); // a venue id, or "new"
  let busy = $state(false);
  let error = $state('');
  let notice = $state('');

  $effect(() => {
    const want = id;
    error = '';
    Promise.all([api.chapter(slug), api.venues(slug), api.images(slug), want ? api.event(want) : Promise.resolve(null)]).then(
      ([c, v, i, e]) => {
        chapter = c;
        venues = v;
        images = i;
        event = e;
        form = formFrom(e, c);
        venueChoice = form.venueId;
      },
      (e) => (error = e.message),
    );
  });

  const venue = $derived(venues.find((v) => v.id === venueChoice) ?? null);
  const venuePhoto = $derived(venue?.photoId ? 'venue photo' : '');

  function chooseVenue(value: string) {
    venueChoice = value;
    if (!form) return;
    if (value === 'new') {
      form.venueId = '';
      form.newVenue = { name: '', address: '', yelp: '', map: '' };
    } else {
      form.venueId = value;
      form.newVenue = null;
    }
  }

  async function run(work: () => Promise<AdminEvent>, done: string) {
    error = '';
    notice = '';
    busy = true;
    try {
      const saved = await work();
      if (!event || saved.id !== event.id) {
        navigate(`/admin/events/${saved.id}`);
      }
      event = saved;
      if (chapter) form = formFrom(saved, chapter);
      venueChoice = form?.venueId ?? '';
      venues = await api.venues(slug);
      notice = done;
    } catch (e) {
      error = e instanceof ApiError || e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }

  function save(e: SubmitEvent) {
    e.preventDefault();
    if (!form) return;
    const problem = formProblem(form);
    if (problem) {
      error = problem;
      return;
    }
    const input = $state.snapshot(form);
    run(() => (event ? api.update(event.id, input) : api.create(slug, input)),
      event ? (event.status === 'draft' ? 'Saved.' : 'Saved. The site and feeds show the change now.') : 'Saved as a draft.');
  }

  const messages: Record<Action, string> = {
    publish: 'Published. It is on the site, in the feeds and in subscribed calendars.',
    unpublish: 'Unpublished. It is a draft again and off the site.',
    cancel: 'Cancelled. Calendars and feeds show it as cancelled.',
    reinstate: 'Reinstated. It is on again.',
    duplicate: 'Duplicated as a draft four weeks later. Check the date and venue.',
  };

  function act(action: Action) {
    if (!event) return;
    if (action === 'cancel' && !confirm(`Cancel ${event.title} on ${event.when}? Subscribers will see it as cancelled.`)) return;
    const id = event.id;
    run(() => api.act(id, action), messages[action]);
  }
</script>

<p class="crumb"><a href="/admin/events" onclick={link}>← Events</a></p>

{#if error && !form}
  <p class="error">{error}</p>
{:else if !form || !chapter}
  <p class="muted">Loading…</p>
{:else}
  <div class="title-row">
    <h2>{event ? event.title : 'New event'}</h2>
    {#if event}<span class="status {event.status}">{event.status}</span>{/if}
  </div>
  {#if event}<p class="muted">{event.when}{event.status !== 'draft' ? '' : ' · not on the site yet'}</p>{/if}

  <form onsubmit={save}>
    <label>
      Venue
      <select value={venueChoice} onchange={(e) => chooseVenue((e.currentTarget as HTMLSelectElement).value)}>
        <option value="" disabled>Choose a venue…</option>
        {#each venues as v (v.id)}
          <option value={v.id}>{v.name}{v.address ? ` — ${v.address}` : ''}</option>
        {/each}
        <option value="new">+ New venue…</option>
      </select>
    </label>

    {#if form.newVenue}
      <fieldset>
        <legend>New venue</legend>
        <label>Name <input bind:value={form.newVenue.name} required /></label>
        <label>Address <input bind:value={form.newVenue.address} placeholder="1700 Mission St, San Francisco, CA 94103" /></label>
        <label>Yelp link <input type="url" bind:value={form.newVenue.yelp} placeholder="https://www.yelp.com/biz/…" /></label>
        <label>Map link <input type="url" bind:value={form.newVenue.map} placeholder="Optional; the address is used otherwise" /></label>
      </fieldset>
    {/if}

    <label>
      Title
      <input bind:value={form.title} placeholder={form.newVenue?.name || venue?.name || 'Defaults to the venue name'} />
    </label>

    <div class="when">
      <label>Date <input type="date" bind:value={form.date} required /></label>
      <label>Starts <input type="time" bind:value={form.start} required /></label>
      <label>Ends <input type="time" bind:value={form.end} required /></label>
    </div>
    <p class="hint">Times are in {chapter.timeZone.replace('_', ' ')}. An end before the start runs past midnight.</p>

    <ImagePicker label="Banner" {images} bind:value={form.bannerId} fallback={venuePhoto} />
    <ImagePicker label="Photo" {images} bind:value={form.photoId} fallback={venuePhoto} />

    <label>
      Luma link
      <input type="url" bind:value={form.lumaUrl} placeholder="https://luma.com/… (optional; shows RSVP on Luma)" />
    </label>
    <label>
      Notes
      <textarea bind:value={form.notes} rows="3" placeholder="Optional; shown on the site and in calendars"></textarea>
    </label>

    {#if error}<p class="error" role="alert">{error}</p>{/if}
    {#if notice}<p class="notice" role="status">{notice}</p>{/if}

    <div class="actions">
      <button type="submit" class="button primary" disabled={busy}>{event ? 'Save' : 'Save draft'}</button>
      {#if event?.status === 'draft'}
        <button type="button" class="button go" disabled={busy} onclick={() => act('publish')}>Publish</button>
      {/if}
      {#if event?.status === 'published'}
        <button type="button" class="button" disabled={busy} onclick={() => act('unpublish')}>Unpublish</button>
        <button type="button" class="button danger" disabled={busy} onclick={() => act('cancel')}>Cancel event</button>
      {/if}
      {#if event?.status === 'cancelled'}
        <button type="button" class="button" disabled={busy} onclick={() => act('reinstate')}>Reinstate</button>
      {/if}
      {#if event}
        <button type="button" class="button" disabled={busy} onclick={() => act('duplicate')}>Duplicate</button>
        {#if event.status !== 'draft'}<a class="button" href={event.url} target="_blank" rel="noopener">View on site</a>{/if}
      {/if}
    </div>
  </form>
{/if}

<style>
  .crumb {
    margin: 0 0 8px;
    font-size: 14px;
  }
  .title-row {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  h2 {
    margin: 0;
  }
  form {
    margin-top: 14px;
  }
  label {
    display: block;
    margin: 12px 0;
    font-weight: bold;
    font-size: 14px;
  }
  input,
  select,
  textarea {
    display: block;
    width: 100%;
    box-sizing: border-box;
    margin-top: 4px;
    padding: 8px;
    border: 1px solid #ccc;
    border-radius: 6px;
    font: inherit;
    font-weight: normal;
  }
  fieldset {
    border: 1px solid #e5e5e5;
    border-radius: 8px;
    padding: 4px 12px;
  }
  legend {
    font-size: 13px;
    color: #666;
  }
  .when {
    display: grid;
    grid-template-columns: 2fr 1fr 1fr;
    gap: 10px;
  }
  .when label {
    margin-bottom: 0;
  }
  .hint,
  .muted {
    color: #666;
    font-size: 13px;
    margin: 4px 0;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: 18px;
  }
  .button {
    display: inline-block;
    padding: 8px 14px;
    border: 1px solid #007bff;
    border-radius: 6px;
    background: white;
    color: #007bff;
    font: inherit;
    font-size: 14px;
    cursor: pointer;
  }
  .button:hover {
    text-decoration: none;
    background: #eef5ff;
  }
  .button:disabled {
    opacity: 0.5;
    cursor: default;
  }
  .button.primary {
    background: #007bff;
    color: white;
  }
  .button.go {
    border-color: #1d6b34;
    color: #1d6b34;
  }
  .button.danger {
    border-color: #9b1c1c;
    color: #9b1c1c;
  }
  .error {
    color: #9b1c1c;
  }
  .notice {
    color: #1d6b34;
  }
  .status {
    font-size: 12px;
    padding: 2px 8px;
    border-radius: 999px;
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
  @media (max-width: 480px) {
    .when {
      grid-template-columns: 1fr 1fr;
    }
    .when label:first-child {
      grid-column: 1 / -1;
    }
  }
</style>
