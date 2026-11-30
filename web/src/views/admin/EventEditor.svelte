<!--
  The event form, with a live preview of the public page beside it.

  Explicit Save. Edits are tracked against the last saved copy: leaving with
  unsaved work asks first, and an action on the event (publish, cancel, …)
  saves the form before it runs, so it never acts on, or throws away, edits
  the organizer can see on screen. What an action does in public is said in
  a confirm dialog before it happens. Problems show beside their fields once
  a field has been visited or a save tried. Ctrl/Cmd+S saves.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import {
    api, endsNextDay, fieldOrder, formErrors, formFrom, isDirty, venueErrors, ApiError,
    type AdminEvent, type LocationInfo, type Errors, type EventInput, type Field, type ImageInfo,
    type NewVenue, type VenueInfo,
  } from '../../lib/adminApi';
  import {
    confirmCopy, daysUntil, doneMessage, longDate, previewOf, relativeDay, standing, weekdayOfMonth,
    type Deed,
  } from '../../lib/adminEvents';
  import { ask, dialog, flash } from './dialog.svelte';
  import EventPreview from './EventPreview.svelte';
  import ImagePicker from './ImagePicker.svelte';
  import SocialPosts from './SocialPosts.svelte';
  import VenueFields from './VenueFields.svelte';
  import { link, navigate, setLeaveGuard } from './router.svelte';

  let { slug, id }: { slug: string; id: string | null } = $props();

  let location = $state<LocationInfo | null>(null);
  let venues = $state<VenueInfo[]>([]);
  let images = $state<ImageInfo[]>([]);
  let event = $state<AdminEvent | null>(null);
  let form = $state<EventInput | null>(null);
  let saved = $state<EventInput | null>(null); // the form as last loaded or saved
  let loadError = $state('');
  let busy = $state(false);
  let error = $state('');

  let touched = $state<Partial<Record<Field, boolean>>>({});
  let tried = $state(false); // a save was tried: show every problem
  let refused = $state<Errors>({}); // what the server said about a field

  function load() {
    loadError = '';
    Promise.all([api.location(slug), api.venues(slug), api.images(slug), id ? api.event(id) : Promise.resolve(null)]).then(
      ([c, v, i, e]) => {
        location = c;
        venues = v;
        images = i;
        adopt(e);
      },
      (e) => (loadError = e.message),
    );
  }
  $effect(load);

  /** Takes the server's copy as the new starting point. */
  function adopt(e: AdminEvent | null) {
    if (!location) return;
    event = e;
    form = formFrom(e, location);
    saved = formFrom(e, location);
    touched = {};
    tried = false;
    refused = {};
    error = '';
    venueEdit = null;
  }

  const dirty = $derived(!!form && !!saved && isDirty(form, saved));
  const errors = $derived(form ? formErrors(form) : {});
  /** The messages to show now, by field. */
  const shown = $derived.by(() => {
    const out: Errors = { ...refused };
    for (const f of fieldOrder) if (errors[f] && (tried || touched[f])) out[f] = errors[f];
    return out;
  });
  const touch = (f: Field) => (touched[f] = true);

  const venue = $derived(venues.find((v) => v.id === form?.venueId) ?? null);
  const venueChoice = $derived(form?.newVenue ? 'new' : (form?.venueId ?? ''));
  const venuePhoto = $derived(venue?.photoId ? "the venue's photo" : '');
  const preview = $derived(form ? previewOf(form, venues, images) : null);

  const days = $derived(form ? daysUntil(form.date) : null);
  const dateHint = $derived.by(() => {
    if (!form || days === null) return '';
    return `${longDate(form.date)}, ${weekdayOfMonth(form.date)}; ${relativeDay(days)}.`;
  });
  // A date behind us is allowed (recording a past night) but is usually a slip.
  const datePassed = $derived(days !== null && days < 0 && event?.status !== 'published' && event?.status !== 'cancelled');

  function chooseVenue(value: string) {
    if (!form) return;
    // A title that only repeats the old venue's name follows the new venue.
    const old = form.newVenue?.name ?? venue?.name ?? '';
    if (form.title.trim() === old.trim()) form.title = '';
    venueEdit = null;
    if (value === 'new') {
      form.venueId = '';
      form.newVenue = { name: '', address: '', yelp: '', map: '' };
      tick().then(() => document.getElementById('new-venue-name')?.focus());
    } else {
      form.venueId = value;
      form.newVenue = null;
    }
    touch('venue');
  }

  const inputId: Record<Field, string> = {
    venue: 'ev-venue', 'venue.name': 'new-venue-name', 'venue.yelp': 'new-venue-yelp', 'venue.map': 'new-venue-map',
    date: 'ev-date', start: 'ev-start', end: 'ev-end', lumaUrl: 'ev-luma', notes: 'ev-notes',
  };

  function fail(e: unknown) {
    error = e instanceof Error ? e.message : String(e);
    if (e instanceof ApiError && e.field && e.field in inputId) {
      const field = e.field as Field;
      refused = { [field]: e.message };
      tick().then(() => document.getElementById(inputId[field])?.focus());
    }
  }

  /** Saves the form. Returns the saved event, or null when it could not be saved. */
  async function saveForm(): Promise<AdminEvent | null> {
    if (!form || busy) return null;
    tried = true;
    refused = {};
    error = '';
    const wrong = fieldOrder.filter((f) => errors[f]);
    if (wrong.length > 0) {
      error = wrong.length === 1 ? errors[wrong[0]]! : `${wrong.length} things need fixing before this can be saved.`;
      document.getElementById(inputId[wrong[0]])?.focus();
      return null;
    }
    busy = true;
    try {
      const input = $state.snapshot(form);
      const addedVenue = !!input.newVenue;
      const result = event ? await api.update(event.id, input) : await api.create(slug, input);
      if (addedVenue) venues = await api.venues(slug).catch(() => venues);
      adopt(result);
      return result;
    } catch (e) {
      fail(e);
      return null;
    } finally {
      busy = false;
    }
  }

  async function save(e?: SubmitEvent) {
    e?.preventDefault();
    const isNew = !event;
    if (!isNew && !dirty) return;
    const result = await saveForm();
    if (!result) return;
    flash(result.status === 'draft' ? (isNew ? 'Saved as a draft. Publish it when it is ready.' : 'Draft saved.')
      : 'Saved. The site, feeds and calendars show the change.');
    if (isNew) navigate(`/admin/events/${result.id}`, true);
  }

  /** Publish, unpublish, cancel, reinstate, duplicate or delete, after asking. */
  async function act(action: Deed) {
    if (!event || busy) return;
    const unsaved = dirty && action !== 'delete';
    const question = confirmCopy(action, event, unsaved) ??
      (unsaved ? { title: 'Save your changes first?', body: 'The copy is made from the saved event.', confirm: 'Save and copy' } : null);
    if (question && !(await ask(question))) return;
    if (unsaved && !(await saveForm())) return;
    const target = event;
    busy = true;
    error = '';
    try {
      if (action === 'delete') {
        await api.remove(target.id);
        flash(doneMessage('delete', target));
        navigate('/admin/events', true);
        return;
      }
      const result = await api.act(target.id, action);
      flash(doneMessage(action, result));
      if (action === 'duplicate') navigate(`/admin/events/${result.id}`, true);
      else adopt(result);
    } catch (e) {
      fail(e);
    } finally {
      busy = false;
    }
  }

  // ---- unsaved changes

  $effect(() => {
    setLeaveGuard(async () =>
      !dirty || ask({
        title: 'Leave without saving?',
        body: 'Your changes to this event have not been saved.',
        confirm: 'Discard changes',
        cancel: 'Keep editing',
        danger: true,
      }));
    return () => setLeaveGuard(null);
  });

  // Closing the tab, reloading, signing out: the browser asks.
  $effect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = '';
    };
    addEventListener('beforeunload', warn);
    return () => removeEventListener('beforeunload', warn);
  });

  function shortcut(e: KeyboardEvent) {
    if ((e.metaKey || e.ctrlKey) && !e.altKey && e.key.toLowerCase() === 's') {
      e.preventDefault();
      if (!dialog.current) save();
    }
  }

  // ---- fixing the chosen venue's details, saved separately from the event

  let venueEdit = $state<NewVenue | null>(null);
  let venueTried = $state(false);
  let venueBusy = $state(false);
  let venueError = $state('');
  const venueShown = $derived(venueEdit && venueTried ? venueErrors(venueEdit) : {});

  function editVenue() {
    if (!venue) return;
    venueEdit = { name: venue.name, address: venue.address, yelp: venue.yelp, map: venue.map };
    venueTried = false;
    venueError = '';
    tick().then(() => document.getElementById('edit-venue-name')?.focus());
  }

  function closeVenue() {
    venueEdit = null;
    tick().then(() => document.getElementById('edit-venue')?.focus());
  }

  async function saveVenue() {
    if (!venueEdit || !venue || venueBusy) return;
    venueTried = true;
    venueError = '';
    const problems = venueErrors(venueEdit);
    const first = (['venue.name', 'venue.yelp', 'venue.map'] as const).find((f) => problems[f]);
    if (first) {
      document.getElementById('edit-venue-' + first.slice(6))?.focus();
      return;
    }
    venueBusy = true;
    try {
      const updated = await api.updateVenue(venue.id, $state.snapshot(venueEdit));
      venues = venues.map((v) => (v.id === updated.id ? { ...v, ...updated, events: v.events } : v));
      flash(venue.events > 1 ? `Venue saved. All ${venue.events} events there show the change.` : 'Venue saved.');
      closeVenue();
    } catch (e) {
      venueError = e instanceof Error ? e.message : String(e);
    } finally {
      venueBusy = false;
    }
  }
</script>

<svelte:window onkeydown={shortcut} />

<p class="crumb"><a href="/admin/events" onclick={link}>← Events</a></p>

{#if loadError}
  <p class="error" role="alert">{loadError}</p>
  <button type="button" class="button" onclick={load}>Try again</button>
{:else if !form || !location || !preview}
  <p class="muted" role="status">Loading the event…</p>
{:else}
  <div class="title-row">
    <h2>{event ? event.title : 'New event'}</h2>
    {#if event}<span class="badge {event.status}">{event.status}</span>{/if}
  </div>
  <p class="muted standing">
    {#if event}
      {event.when}. {standing(event, location.timeZone)}
      {#if event.status !== 'draft'}<a href={event.url} target="_blank" rel="noopener">View on the site</a>{/if}
    {:else}
      It starts as a draft. Nothing is public until you publish it.
    {/if}
  </p>

  <div class="editor">
    <form onsubmit={save} novalidate>
      <fieldset>
        <legend>Where</legend>
        <div class="field">
          <label for="ev-venue">Venue</label>
          <select
            id="ev-venue"
            value={venueChoice}
            aria-required="true"
            aria-invalid={shown.venue ? 'true' : undefined}
            aria-describedby="ev-venue-msg"
            onchange={(e) => chooseVenue(e.currentTarget.value)}
            onblur={() => touch('venue')}
          >
            <option value="" disabled>Choose a venue…</option>
            {#each venues as v (v.id)}
              <option value={v.id}>{v.name}{v.address ? ` — ${v.address}` : ''}</option>
            {/each}
            <option value="new">+ New venue…</option>
          </select>
          <p id="ev-venue-msg" class="msg" class:error={!!shown.venue}>{shown.venue ?? ''}</p>
        </div>

        {#if form.newVenue}
          <div class="sub" role="group" aria-label="New venue">
            <p class="sub-title">New venue</p>
            <VenueFields bind:venue={form.newVenue} errors={shown} prefix="new-venue" ontouch={touch} />
          </div>
        {:else if venue}
          {#if venueEdit}
            <div class="sub" role="group" aria-label="Edit {venue.name}">
              <p class="sub-title">Edit {venue.name}</p>
              {#if venue.events > 1}
                <p class="muted">Used for {venue.events} events. A change here shows on all of them.</p>
              {/if}
              <VenueFields bind:venue={venueEdit} errors={venueShown} prefix="edit-venue" onenter={saveVenue} />
              {#if venueError}<p class="error" role="alert">{venueError}</p>{/if}
              <div class="row">
                <button type="button" class="button primary small" disabled={venueBusy} onclick={saveVenue}>
                  {venueBusy ? 'Saving…' : 'Save venue'}
                </button>
                <button type="button" class="button small" disabled={venueBusy} onclick={closeVenue}>Cancel</button>
              </div>
            </div>
          {:else}
            <p class="venue-line">
              {#if venue.address}{venue.address}{:else}<span class="warn">No address yet.</span>{/if}
              {#if venue.yelp}· <a href={venue.yelp} target="_blank" rel="noopener">Yelp</a>{/if}
              {#if preview.map}· <a href={preview.map} target="_blank" rel="noopener">Map</a>{/if}
              <button type="button" class="button small" id="edit-venue" onclick={editVenue}>Edit venue</button>
            </p>
          {/if}
        {/if}
      </fieldset>

      <fieldset>
        <legend>When</legend>
        <div class="when">
          <div class="field">
            <label for="ev-date">Date</label>
            <input
              id="ev-date"
              type="date"
              bind:value={form.date}
              aria-required="true"
              aria-invalid={shown.date ? 'true' : undefined}
              aria-describedby="ev-date-msg"
              onblur={() => touch('date')}
            />
          </div>
          <div class="field">
            <label for="ev-start">Starts</label>
            <input
              id="ev-start"
              type="time"
              bind:value={form.start}
              aria-required="true"
              aria-invalid={shown.start ? 'true' : undefined}
              aria-describedby="ev-time-msg"
              onblur={() => touch('start')}
            />
          </div>
          <div class="field">
            <label for="ev-end">Ends</label>
            <input
              id="ev-end"
              type="time"
              bind:value={form.end}
              aria-required="true"
              aria-invalid={shown.end ? 'true' : undefined}
              aria-describedby="ev-time-msg"
              onblur={() => touch('end')}
            />
          </div>
        </div>
        <div class="field notes-only">
          <p id="ev-date-msg" class="msg" class:error={!!shown.date}>{shown.date ?? dateHint}</p>
          {#if !shown.date && datePassed}<p class="msg warn">This date has already passed.</p>{/if}
          <p id="ev-time-msg" class="msg" class:error={!!(shown.start || shown.end)}>
            {shown.start ?? shown.end ??
              `Times are in ${location.timeZone.replace(/_/g, ' ')}.${endsNextDay(form.start, form.end) ? ' It ends after midnight, the next day.' : ''}`}
          </p>
        </div>
      </fieldset>

      <fieldset>
        <legend>Pictures</legend>
        <ImagePicker label="Banner" {images} bind:value={form.bannerId} fallback={venuePhoto}
          hint="Behind the venue and the date while this is the featured event, then its tile among past bars. Also the link preview." />
        <ImagePicker label="Photo" {images} bind:value={form.photoId} fallback={venuePhoto}
          hint="The small round picture beside the location's name, and the photo on the home page." />
      </fieldset>

      <fieldset>
        <legend>Details</legend>
        <div class="field">
          <label for="ev-title">Title</label>
          <input
            id="ev-title"
            bind:value={form.title}
            autocomplete="off"
            placeholder={preview.heading}
            aria-describedby="ev-title-msg"
          />
          <p id="ev-title-msg" class="msg">The name in the events list and calendars. Leave it blank to use the venue's name.</p>
        </div>
        <div class="field">
          <label for="ev-luma">Luma link</label>
          <input
            id="ev-luma"
            type="url"
            bind:value={form.lumaUrl}
            placeholder="https://luma.com/…"
            aria-invalid={shown.lumaUrl ? 'true' : undefined}
            aria-describedby="ev-luma-msg"
            onblur={() => touch('lumaUrl')}
          />
          <p id="ev-luma-msg" class="msg" class:error={!!shown.lumaUrl}>
            {shown.lumaUrl ?? 'Optional. Adds an “RSVP on Luma” button.'}
          </p>
        </div>
        <div class="field">
          <label for="ev-notes">Notes</label>
          <textarea
            id="ev-notes"
            bind:value={form.notes}
            rows="3"
            aria-invalid={shown.notes ? 'true' : undefined}
            aria-describedby="ev-notes-msg"
            onblur={() => touch('notes')}
          ></textarea>
          <p id="ev-notes-msg" class="msg" class:error={!!shown.notes}>
            {shown.notes ?? 'Optional. Shown on the site and in calendars: “We have the back patio.”'}
          </p>
        </div>
      </fieldset>

      <div class="bar">
        {#if error}<p class="error" role="alert">{error}</p>{/if}
        <p class="muted state">
          {#if busy}
            Working…
          {:else if dirty}
            <strong>Unsaved changes.</strong>
            {event && event.status !== 'draft' ? 'The site changes when you save.' : ''}
          {:else if event}
            All changes saved.
          {/if}
        </p>
        <div class="row">
          <button type="submit" class="button primary" disabled={busy || (!!event && !dirty)}>
            {!event || event.status === 'draft' ? 'Save draft' : 'Save changes'}
          </button>
          {#if event?.status === 'draft'}
            <button type="button" class="button go" disabled={busy} onclick={() => act('publish')}>
              {dirty ? 'Save and publish…' : 'Publish…'}
            </button>
          {/if}
          {#if event?.status === 'published'}
            <button type="button" class="button" disabled={busy} onclick={() => act('unpublish')}>Unpublish…</button>
            <button type="button" class="button danger" disabled={busy} onclick={() => act('cancel')}>Cancel event…</button>
          {/if}
          {#if event?.status === 'cancelled'}
            <button type="button" class="button" disabled={busy} onclick={() => act('reinstate')}>Reinstate…</button>
          {/if}
          {#if event}
            <button type="button" class="button" disabled={busy} onclick={() => act('duplicate')}>Copy to next month</button>
          {/if}
          {#if event?.status === 'draft'}
            <button type="button" class="button danger" disabled={busy} onclick={() => act('delete')}>Delete draft…</button>
          {/if}
        </div>
        <p class="muted keys">Ctrl or ⌘ + S saves.</p>
      </div>
    </form>

    <EventPreview {preview} status={event?.status ?? null} />
  </div>
  {#if event}<SocialPosts {event} timeZone={location.timeZone} />{/if}
{/if}

<style>
  .title-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
  }
  h2 {
    margin: 0;
    font-size: 26px;
    line-height: 1.15;
    letter-spacing: -0.01em;
    overflow-wrap: anywhere;
  }
  .standing {
    margin: 4px 0 0;
  }
  .editor {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 24px;
    margin-top: 14px;
  }
  /* The form is one panel; its sections are ruled off inside it. */
  form {
    min-width: 0;
    padding: 4px 18px 0;
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--surface);
  }
  fieldset {
    min-width: 0;
    margin: 0;
    padding: 12px 0 8px;
    border: none;
    border-bottom: 1px solid var(--border);
  }
  legend {
    float: left;
    width: 100%;
    padding: 0 0 4px;
    font-size: 12px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.1em;
    color: var(--muted);
  }
  legend + * {
    clear: both;
  }
  .sub {
    margin: 4px 0 12px;
    padding: 4px 12px 10px;
    border-left: 3px solid var(--input-border);
    background: var(--sunken);
    border-radius: 0 8px 8px 0;
  }
  .sub-title {
    margin: 6px 0 0;
    font-weight: bold;
  }
  .venue-line {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin: 0 0 12px;
    font-size: 14px;
  }
  .venue-line .button {
    margin-left: auto;
  }
  .when {
    display: grid;
    grid-template-columns: 2fr 1fr 1fr;
    gap: 10px;
  }
  .when .field {
    margin-bottom: 0;
  }
  .notes-only {
    margin-top: 0;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .bar {
    margin: 0 -18px;
    padding: 10px 18px 12px;
    border-radius: 0 0 12px 12px;
    background: var(--surface);
  }
  form > fieldset:last-of-type {
    border-bottom: none;
  }
  .bar .error,
  .state {
    margin: 0 0 8px;
  }
  .keys {
    margin: 8px 0 0;
    font-size: 12px;
  }
  /* Save stays in reach on a long form, where the screen has room for it. */
  @media (min-width: 600px) and (min-height: 640px) {
    .bar {
      position: sticky;
      bottom: 0;
      border-top: 1px solid var(--border);
    }
  }
  @media (min-width: 900px) {
    .editor {
      grid-template-columns: minmax(0, 1fr) 340px;
      align-items: start;
    }
    .editor > :global(.preview) {
      position: sticky;
      top: 16px;
    }
  }
  @media (max-width: 480px) {
    .when {
      grid-template-columns: 1fr 1fr;
    }
    .when .field:first-child {
      grid-column: 1 / -1;
    }
    .keys {
      display: none;
    }
  }
</style>
