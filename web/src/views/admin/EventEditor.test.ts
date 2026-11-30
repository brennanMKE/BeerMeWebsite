import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import ConfirmDialog from './ConfirmDialog.svelte';
import { answer, dialog, notice } from './dialog.svelte';
import EventEditor from './EventEditor.svelte';
import { navigate, route } from './router.svelte';

const sfLocation = { id: 'c', slug: 'sf', name: 'SF Beer', timeZone: 'America/Los_Angeles', defaultStart: '18:00', defaultEnd: '20:00', url: '' };
const fox = { id: 'v1', name: 'Crafty Fox', address: '1700 Mission St', yelp: '', map: '', photoId: null, events: 2 };
const zam = { id: 'v2', name: 'Zam Zam', address: '1633 Haight St', yelp: 'https://www.yelp.com/biz/zam-zam', map: '', photoId: null, events: 1 };
const ID = '11111111-1111-4111-8111-111111111111';
const draft = {
  id: ID, title: 'Crafty Fox', status: 'draft', date: '2026-12-08', start: '18:00', end: '20:00',
  when: 'Tuesday, 12/8, 6PM', venue: fox, bannerId: null, photoId: null, notes: '', lumaUrl: '', sequence: 0,
  publishedAt: null, updatedAt: '', url: 'https://www.beerbeerbeer.me/sf/#event-' + ID, upcoming: true,
};

function respond(body: unknown, status = 200) {
  return Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }));
}

type Call = { url: string; method: string; body: any };

/** Stubs the API. `more` answers a call first; null falls through to the defaults. */
function stub(more: (c: Call) => Promise<Response> | null = () => null) {
  const calls: Call[] = [];
  vi.stubGlobal('fetch', (url: string, init?: RequestInit) => {
    const c = { url, method: init?.method ?? 'GET', body: init?.body ? JSON.parse(String(init.body)) : undefined };
    calls.push(c);
    const special = more(c);
    if (special) return special;
    if (url.includes('/venues?')) return respond({ items: [fox, zam], nextCursor: null });
    if (url.includes('/images?')) return respond({ items: [], nextCursor: null });
    if (url === '/api/v1/admin/locations/sf') return respond(sfLocation);
    if (url.endsWith('/social-posts')) return respond({ items: [], nextCursor: null });
    if (url === '/api/v1/admin/events/' + ID && c.method === 'GET') return respond(draft);
    return respond({ error: { code: 'internal', message: 'unexpected ' + url } }, 500);
  });
  return calls;
}

window.scrollTo = () => {}; // jsdom has none
const tick = () => new Promise((r) => setTimeout(r, 0));
async function settle() {
  for (let i = 0; i < 4; i++) await tick();
  flushSync();
}
const $ = <T extends HTMLElement>(sel: string) => document.querySelector(sel) as T;
const button = (text: string) => [...document.querySelectorAll('button')].find((b) => b.textContent?.trim().startsWith(text))!;
function type(sel: string, value: string) {
  const el = $<HTMLInputElement>(sel);
  el.value = value;
  el.dispatchEvent(new Event('input', { bubbles: true }));
  flushSync();
}
function choose(value: string) {
  const select = $<HTMLSelectElement>('#ev-venue');
  select.value = value;
  select.dispatchEvent(new Event('change', { bubbles: true }));
  flushSync();
}
const writes = (calls: Call[]) => calls.filter((c) => c.method !== 'GET').map((c) => `${c.method} ${c.url}`);

describe('EventEditor', () => {
  let apps: Array<ReturnType<typeof mount>> = [];
  async function open(id: string | null) {
    document.body.innerHTML = '';
    await navigate(id ? `/admin/events/${id}` : '/admin/events/new', true);
    apps = [
      mount(EventEditor, { target: document.body, props: { slug: 'sf', id } }),
      mount(ConfirmDialog, { target: document.body }),
    ];
    await settle();
  }
  afterEach(() => {
    apps.forEach((a) => unmount(a));
    apps = [];
    if (dialog.current) answer(false);
    notice.text = '';
    vi.unstubAllGlobals();
  });

  it('creates a draft at a chosen venue', async () => {
    const calls = stub((c) => (c.method === 'POST' && c.url.endsWith('/events') ? respond(draft, 201) : null));
    await open(null);

    const select = $<HTMLSelectElement>('#ev-venue');
    expect([...select.options].map((o) => o.textContent)).toContain('Crafty Fox — 1700 Mission St');
    expect($<HTMLInputElement>('#ev-start').value).toBe('18:00');
    type('#ev-date', '2026-12-08');
    expect($('#ev-date-msg').textContent).toContain('Tuesday, December 8, 2026, the second Tuesday of December');

    // Saving without a venue says so beside the field, puts focus there, and sends nothing.
    $<HTMLFormElement>('form').requestSubmit();
    await settle();
    expect($('#ev-venue-msg').textContent).toBe('Choose a venue, or add a new one.');
    expect(select.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(select);
    expect($('[role=alert]').textContent).toBe('Choose a venue, or add a new one.');
    expect(writes(calls)).toEqual([]);

    choose('v1');
    expect(select.getAttribute('aria-invalid')).toBeNull();
    $<HTMLFormElement>('form').requestSubmit();
    await settle();

    const post = calls.find((c) => c.method === 'POST')!;
    expect(post.url).toBe('/api/v1/admin/locations/sf/events');
    expect(post.body).toMatchObject({ venueId: 'v1', date: '2026-12-08', start: '18:00', end: '20:00', newVenue: null });
    expect(location.pathname).toBe('/admin/events/' + ID);
    expect(notice.text).toBe('Saved as a draft. Publish it when it is ready.');
    expect(document.body.textContent).toContain('Publish');
  });

  it('shows the public page live as the form changes', async () => {
    stub();
    await open(ID);
    const preview = $('.preview');
    expect(preview.querySelector('.heading')?.textContent).toBe('Crafty Fox');
    expect(preview.querySelector('.when')?.textContent?.replace(/\s+/g, ' ').trim()).toBe('Tue, Dec 8 · 6:00 – 8:00 PM');
    // Without a Luma link the calendar is the main button, as on the page.
    expect(preview.querySelector('span.pill.primary')?.textContent).toBe('Add to calendar');
    expect(preview.textContent).not.toContain('RSVP on Luma');

    type('#ev-luma', 'https://luma.com/sfbeer');
    type('#ev-start', '18:30');
    expect(preview.querySelector('a.pill.primary')?.getAttribute('href')).toBe('https://luma.com/sfbeer');
    expect(preview.querySelector('span.pill.primary')).toBeNull();
    expect(preview.querySelector('.line')?.textContent).toContain('Crafty Fox, Tuesday, 12/8, 6:30PM');

    // A title that only repeated the old venue's name follows the new venue.
    choose('v2');
    expect($<HTMLInputElement>('#ev-title').value).toBe('');
    expect(preview.querySelector('.heading')?.textContent).toBe('Zam Zam');
    expect(preview.querySelector('.line')?.textContent).toContain('Zam Zam, Tuesday');
    expect(preview.querySelector('.where a')?.getAttribute('href')).toContain('maps.apple.com');
  });

  it('saves unsaved edits before publishing, after asking', async () => {
    const calls = stub((c) => {
      if (c.method === 'PATCH') return respond({ ...draft, notes: c.body.notes });
      if (c.url.endsWith('/publish')) return respond({ ...draft, notes: 'Back patio', status: 'published', publishedAt: '2026-11-29T20:00:00Z' });
      return null;
    });
    await open(ID);
    const save = button('Save draft') as HTMLButtonElement;
    expect(save.disabled).toBe(true);
    expect(document.body.textContent).toContain('All changes saved.');

    type('#ev-notes', 'Back patio');
    expect(save.disabled).toBe(false);
    expect(document.body.textContent).toContain('Unsaved changes.');

    button('Save and publish').click();
    await settle();
    expect($('dialog').hasAttribute('open')).toBe(true);
    expect($('#confirm-title').textContent).toBe('Publish Crafty Fox?');
    expect($('#confirm-body').textContent).toContain('Your unsaved changes are saved first.');
    expect(writes(calls)).toEqual([]); // nothing happens until confirmed

    ($('dialog').querySelector('button.primary') as HTMLButtonElement)?.click();
    await settle();
    expect(writes(calls)).toEqual([`PATCH /api/v1/admin/events/${ID}`, `POST /api/v1/admin/events/${ID}/publish`]);
    expect(calls.find((c) => c.method === 'PATCH')!.body.notes).toBe('Back patio');
    expect($('dialog').hasAttribute('open')).toBe(false);
    expect($('.badge').textContent).toBe('published');
    expect(notice.text).toMatch(/^Published\./);
    expect(document.body.textContent).toContain('All changes saved.');
  });

  it('does nothing when the organizer backs out of a confirm', async () => {
    const calls = stub();
    await open(ID);
    button('Delete draft').click();
    await settle();
    expect($('#confirm-title').textContent).toBe('Delete this draft?');
    // A destructive question starts on the safe answer.
    expect(document.activeElement?.textContent?.trim()).toBe('Keep it');
    (document.activeElement as HTMLButtonElement).click();
    await settle();
    expect(writes(calls)).toEqual([]);
    expect(location.pathname).toBe('/admin/events/' + ID);
  });

  it('deletes a draft and goes back to the list', async () => {
    const calls = stub((c) => (c.method === 'DELETE' ? Promise.resolve(new Response(null, { status: 204 })) : null));
    await open(ID);
    type('#ev-notes', 'unsaved, and about to be deleted with the draft');
    button('Delete draft').click();
    await settle();
    ($('dialog').querySelector('button.danger') as HTMLButtonElement).click();
    await settle();
    expect(writes(calls)).toEqual([`DELETE /api/v1/admin/events/${ID}`]);
    expect(location.pathname).toBe('/admin/events');
    expect(notice.text).toBe('Draft deleted.');
  });

  it('asks before leaving with unsaved changes', async () => {
    stub();
    await open(ID);
    navigate('/admin/events'); // nothing changed: leaves at once
    await settle();
    expect(route.path).toBe('/admin/events');

    await navigate('/admin/events/' + ID, true);
    type('#ev-notes', 'Back patio');
    navigate('/admin/events');
    await settle();
    expect($('#confirm-title').textContent).toBe('Leave without saving?');
    button('Keep editing').click();
    await settle();
    expect(route.path).toBe('/admin/events/' + ID);
    expect($<HTMLTextAreaElement>('#ev-notes').value).toBe('Back patio');

    navigate('/admin/events');
    await settle();
    button('Discard changes').click();
    await settle();
    expect(route.path).toBe('/admin/events');
  });

  it('saves with Ctrl+S and shows a refusal beside its field', async () => {
    const calls = stub((c) => (c.method === 'PATCH' ? respond({ error: { code: 'validation', message: 'An event can last at most 12 hours.', fields: { end: 'An event can last at most 12 hours.' } } }, 400) : null));
    await open(ID);
    type('#ev-notes', 'Back patio');
    const key = new KeyboardEvent('keydown', { key: 's', ctrlKey: true, cancelable: true });
    window.dispatchEvent(key);
    await settle();
    expect(key.defaultPrevented).toBe(true);
    expect(writes(calls)).toEqual([`PATCH /api/v1/admin/events/${ID}`]);
    expect($('#ev-time-msg').textContent?.trim()).toBe('An event can last at most 12 hours.');
    expect($('#ev-end').getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe($('#ev-end'));
    // The edit is still there to fix and save again.
    expect($<HTMLTextAreaElement>('#ev-notes').value).toBe('Back patio');
    expect(document.body.textContent).toContain('Unsaved changes.');
  });

  it("fixes the venue's details without touching the event", async () => {
    const calls = stub((c) => (c.method === 'PATCH' && c.url === '/api/v1/admin/venues/v1' ? respond({ ...fox, ...c.body }) : null));
    await open(ID);
    button('Edit venue').click();
    await settle();
    expect(document.body.textContent).toContain('Used for 2 events');
    expect(document.activeElement).toBe($('#edit-venue-name'));

    type('#edit-venue-yelp', 'yelp.com/fox');
    button('Save venue').click();
    await settle();
    expect($('#edit-venue-yelp-msg').textContent).toBe('The Yelp link must start with https://.');
    expect(writes(calls)).toEqual([]);

    type('#edit-venue-yelp', 'https://www.yelp.com/biz/crafty-fox');
    type('#edit-venue-address', '1700 Mission St, San Francisco');
    button('Save venue').click();
    await settle();
    expect(writes(calls)).toEqual(['PATCH /api/v1/admin/venues/v1']);
    expect(calls.at(-1)!.body).toEqual({ name: 'Crafty Fox', address: '1700 Mission St, San Francisco', yelp: 'https://www.yelp.com/biz/crafty-fox', map: '' });
    expect($('.preview .where')?.textContent).toContain('1700 Mission St, San Francisco');
    expect(notice.text).toBe('Venue saved. All 2 events there show the change.');
    expect(document.body.textContent).toContain('All changes saved.'); // the event form is not dirty
  });
});
