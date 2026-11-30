import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import EventEditor from './EventEditor.svelte';

const chapter = { id: 'c', slug: 'sf', name: 'SF Beer', timeZone: 'America/Los_Angeles', defaultStart: '18:00', defaultEnd: '20:00', url: '' };
const venues = [{ id: 'v1', name: 'Crafty Fox', address: '1700 Mission St', yelp: '', map: '', photoId: null, events: 1 }];
const created = {
  id: '11111111-1111-4111-8111-111111111111', title: 'Crafty Fox', status: 'draft', date: '2026-12-08', start: '18:00', end: '20:00',
  when: 'Tuesday, 12/8, 6PM', venue: venues[0], bannerId: null, photoId: null, notes: '', lumaUrl: '', sequence: 0,
  publishedAt: null, updatedAt: '', url: '', upcoming: true,
};

function respond(body: unknown, status = 200) {
  return Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }));
}

const tick = () => new Promise((r) => setTimeout(r, 0));

describe('EventEditor', () => {
  let app: ReturnType<typeof mount> | null = null;
  afterEach(() => {
    if (app) unmount(app);
    app = null;
    vi.unstubAllGlobals();
  });

  it('creates a draft at a chosen venue', async () => {
    const calls: Array<[string, RequestInit | undefined]> = [];
    vi.stubGlobal('fetch', (url: string, init?: RequestInit) => {
      calls.push([url, init]);
      if (url.endsWith('/venues')) return respond(venues);
      if (url.endsWith('/images')) return respond([]);
      if (url.endsWith('/events') && init?.method === 'POST') return respond(created, 201);
      if (url === '/api/admin/chapters/sf') return respond(chapter);
      return respond({ error: 'unexpected ' + url }, 500);
    });
    document.body.innerHTML = '';
    app = mount(EventEditor, { target: document.body, props: { slug: 'sf', id: null } });
    await tick();
    flushSync();

    const select = document.querySelector('select') as HTMLSelectElement;
    expect([...select.options].map((o) => o.textContent)).toContain('Crafty Fox — 1700 Mission St');
    expect((document.querySelector('input[type=time]') as HTMLInputElement).value).toBe('18:00');

    const date = document.querySelector('input[type=date]') as HTMLInputElement;
    date.value = '2026-12-08';
    date.dispatchEvent(new Event('input'));
    flushSync();

    // Saving without a venue explains what is missing and sends nothing.
    (document.querySelector('form') as HTMLFormElement).requestSubmit();
    flushSync();
    expect(document.querySelector('.error')?.textContent).toBe('Choose a venue, or add a new one.');
    expect(calls.some(([, i]) => i?.method === 'POST')).toBe(false);

    select.value = 'v1';
    select.dispatchEvent(new Event('change', { bubbles: true }));
    flushSync();
    (document.querySelector('form') as HTMLFormElement).requestSubmit();
    await tick();
    await tick();
    flushSync();

    const post = calls.find(([, i]) => i?.method === 'POST');
    expect(post?.[0]).toBe('/api/admin/chapters/sf/events');
    expect(JSON.parse(String(post?.[1]?.body))).toMatchObject({ venueId: 'v1', date: '2026-12-08', start: '18:00', end: '20:00', newVenue: null });
    expect(location.pathname).toBe('/admin/events/' + created.id);
    expect(document.querySelector('.notice')?.textContent).toBe('Saved as a draft.');
    expect(document.body.textContent).toContain('Publish');
  });
});
