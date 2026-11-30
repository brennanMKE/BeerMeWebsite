import { afterEach, describe, expect, it, vi } from 'vitest';
import { api, ApiError, endsNextDay, formErrors, formFrom, formProblem, isDirty, venueErrors, type LocationInfo } from './adminApi';

const sfLocation: LocationInfo = {
  id: 'c', slug: 'sf', name: 'SF Beer', timeZone: 'America/Los_Angeles', defaultStart: '18:00', defaultEnd: '20:00', url: '',
};

describe('form', () => {
  it('starts a new event at the location default times', () => {
    const f = formFrom(null, sfLocation);
    expect([f.start, f.end, f.date]).toEqual(['18:00', '20:00', '']);
  });
  it('explains what is missing', () => {
    const f = formFrom(null, sfLocation);
    expect(formProblem(f)).toBe('Choose a venue, or add a new one.');
    f.venueId = 'v';
    expect(formProblem(f)).toBe('Choose a date.');
    f.date = '2026-12-08';
    expect(formProblem(f)).toBeNull();
    f.lumaUrl = 'https://example.com/x';
    expect(formProblem(f)).toMatch(/Luma/);
    f.lumaUrl = 'https://luma.com/abc';
    f.venueId = '';
    f.newVenue = { name: ' ', address: '', yelp: '', map: '' };
    expect(formProblem(f)).toBe('The new venue needs a name.');
  });
  it('names every field with a problem', () => {
    const f = formFrom(null, sfLocation);
    f.start = '';
    f.lumaUrl = 'http://luma.com/x';
    f.notes = 'x'.repeat(2001);
    expect(Object.keys(formErrors(f)).sort()).toEqual(['date', 'lumaUrl', 'notes', 'start', 'venue']);
    f.newVenue = { name: 'Zam Zam', address: '', yelp: 'yelp.com/zam', map: 'http://maps.example/x' };
    const e = formErrors(f);
    expect(e.venue).toBeUndefined();
    expect(e['venue.yelp']).toMatch(/https/);
    expect(e['venue.map']).toMatch(/https/);
    expect(venueErrors({ name: '', address: '', yelp: '', map: '' })['venue.name']).toBe('The venue needs a name.');
  });
  it('lets a night run past midnight, up to 12 hours', () => {
    const f = { ...formFrom(null, sfLocation), venueId: 'v', date: '2026-12-08', start: '21:00', end: '01:00' };
    expect(endsNextDay(f.start, f.end)).toBe(true);
    expect(formErrors(f)).toEqual({});
    f.start = '06:00';
    f.end = '23:00';
    expect(formErrors(f).end).toBe('An event can last at most 12 hours.');
    f.end = '06:00'; // a full day
    expect(formErrors(f).end).toBeDefined();
  });
  it('knows when the form has unsaved changes', () => {
    const saved = formFrom(null, sfLocation);
    const f = formFrom(null, sfLocation);
    expect(isDirty(f, saved)).toBe(false);
    f.notes = 'Back patio';
    expect(isDirty(f, saved)).toBe(true);
    f.notes = '';
    expect(isDirty(f, saved)).toBe(false);
  });
});

describe('api', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('carries the field a refusal is about', async () => {
    vi.stubGlobal('fetch', () =>
      Promise.resolve(new Response(JSON.stringify({ error: { code: 'validation', message: 'Give an end time.', fields: { end: 'Give an end time.' } } }), { status: 400 })));
    const err = await api.update('e1', formFrom(null, sfLocation)).catch((e) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect([err.message, err.field, err.status]).toEqual(['Give an end time.', 'end', 400]);
  });
  it('deletes a draft with DELETE and no body back', async () => {
    const calls: Array<[string, string | undefined]> = [];
    vi.stubGlobal('fetch', (url: string, init?: RequestInit) => {
      calls.push([url, init?.method]);
      return Promise.resolve(new Response(null, { status: 204 }));
    });
    await expect(api.remove('e1')).resolves.toBeUndefined();
    expect(calls).toEqual([['/api/v1/admin/events/e1', 'DELETE']]);
  });
  it('reads every page of a list', async () => {
    const urls: string[] = [];
    vi.stubGlobal('fetch', (url: string) => {
      urls.push(url);
      const body = url.includes('cursor=') ? { items: [{ id: 'b' }], nextCursor: null } : { items: [{ id: 'a' }], nextCursor: 'c1' };
      return Promise.resolve(new Response(JSON.stringify(body), { status: 200 }));
    });
    expect((await api.events('sf')).map((e) => e.id)).toEqual(['a', 'b']);
    expect(urls).toEqual([
      '/api/v1/admin/locations/sf/events?detail=true&limit=200',
      '/api/v1/admin/locations/sf/events?detail=true&limit=200&cursor=c1',
    ]);
  });
  it('clears an image with an empty id, since a missing one means no change', async () => {
    let sent: Record<string, unknown> = {};
    vi.stubGlobal('fetch', (_url: string, init?: RequestInit) => {
      sent = JSON.parse(String(init?.body));
      return Promise.resolve(new Response('{}', { status: 200 }));
    });
    await api.update('e1', { ...formFrom(null, sfLocation), bannerId: null, photoId: 'p1' });
    expect([sent.bannerId, sent.photoId]).toEqual(['', 'p1']);
  });
  it('says so when the server cannot be reached', async () => {
    vi.stubGlobal('fetch', () => Promise.reject(new TypeError('Failed to fetch')));
    await expect(api.events('sf')).rejects.toThrow(/reach the server/);
  });
});
