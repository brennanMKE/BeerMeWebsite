import { describe, expect, it } from 'vitest';
import type { AdminEvent, EventInput, ImageInfo, VenueInfo } from './adminApi';
import {
  confirmCopy, daysUntil, doneMessage, longDate, mapURL, missing, plan, previewOf, readiness, relativeDay, shortDate, shortWhen, standing,
  timeRange, weekdayOfMonth,
} from './adminEvents';

function ev(id: string, status: AdminEvent['status'], date: string, upcoming: boolean, more: Partial<AdminEvent> = {}): AdminEvent {
  return {
    id, title: id, status, date, start: '18:00', end: '20:00', when: 'Tuesday, 12/8, 6PM', venue: null, bannerId: null,
    photoId: null, notes: '', lumaUrl: '', sequence: 0, publishedAt: null, updatedAt: '', url: '', upcoming, ...more,
  };
}

// The same strings internal/api and internal/feeds write, so the preview matches the page.
describe('dates', () => {
  it('writes them as the public page does', () => {
    expect(longDate('2026-12-08')).toBe('Tuesday, December 8, 2026');
    expect(shortWhen('2026-12-08', '18:00')).toBe('Tuesday, 12/8, 6PM');
    expect(shortWhen('2026-05-21', '18:30')).toBe('Thursday, 5/21, 6:30PM');
    expect(timeRange('18:00', '20:00')).toBe('6:00 – 8:00 PM');
    expect(timeRange('11:00', '13:00')).toBe('11:00 AM – 1:00 PM');
    expect(timeRange('21:00', '01:00')).toBe('9:00 PM – 1:00 AM');
    expect(timeRange('00:30', '02:00')).toBe('12:30 – 2:00 AM');
  });
  it('gives nothing for a date that is not one', () => {
    expect([longDate(''), longDate('2026-02-31'), shortWhen('12/8/2026', '18:00'), timeRange('', '20:00')]).toEqual(['', '', '', '']);
  });
  it('names the monthly pattern', () => {
    expect(weekdayOfMonth('2026-12-08')).toBe('the second Tuesday of December');
    expect(weekdayOfMonth('2026-12-01')).toBe('the first Tuesday of December');
    expect(weekdayOfMonth('2026-09-29')).toBe('the fifth Tuesday of September');
  });
  it('counts days from today', () => {
    const today = new Date(2026, 10, 29, 23, 30);
    expect(daysUntil('2026-11-29', today)).toBe(0);
    expect(daysUntil('2026-12-08', today)).toBe(9);
    expect(daysUntil('2026-11-10', today)).toBe(-19);
    expect([0, 1, 9, -1, -19].map(relativeDay)).toEqual(['today', 'tomorrow', 'in 9 days', 'yesterday', '19 days ago']);
  });
});

describe('preview', () => {
  const venues: VenueInfo[] = [
    { id: 'v1', name: 'Crafty Fox', address: '1700 Mission St', yelp: 'https://yelp.com/biz/fox', map: '', photoId: 'i2', events: 2 },
  ];
  const images = [{ id: 'i1', alt: 'Taps' }, { id: 'i2', alt: 'The Fox' }] as ImageInfo[];
  const form: EventInput = {
    title: '', date: '2026-12-08', start: '18:00', end: '20:00', venueId: 'v1', newVenue: null, bannerId: 'i1', photoId: null,
    notes: ' Back patio ', lumaUrl: '',
  };

  it('shows what the public page will', () => {
    const p = previewOf(form, venues, images);
    expect(p).toMatchObject({
      heading: 'Crafty Fox', listTitle: 'Crafty Fox', date: 'Tuesday, December 8, 2026', day: 'Tue, Dec 8', timeRange: '6:00 – 8:00 PM',
      when: 'Tuesday, 12/8, 6PM', address: '1700 Mission St', yelp: 'https://yelp.com/biz/fox', notes: 'Back patio', luma: '',
    });
    expect(p.map).toBe('https://maps.apple.com/?q=Crafty+Fox%2C+1700+Mission+St');
    // Its own banner; the venue's photo where it has none.
    expect([p.banner?.id, p.photo?.id]).toEqual(['i1', 'i2']);
  });
  it('follows a new venue and a title of its own', () => {
    const p = previewOf(
      { ...form, title: 'Holiday party', venueId: '', bannerId: null, newVenue: { name: 'Zam Zam', address: '', yelp: '', map: '' } },
      venues, images,
    );
    expect([p.heading, p.listTitle, p.address, p.map, p.banner, p.photo]).toEqual(['Zam Zam', 'Holiday party', '', '', null, null]);
  });
  it('prefers the venue map link', () => {
    expect(mapURL({ name: 'X', address: '1 St', yelp: '', map: ' https://maps.example/x ' })).toBe('https://maps.example/x');
  });
});

describe('plan', () => {
  it('leads with the next announced event and sorts the rest', () => {
    const p = plan([
      ev('old', 'published', '2025-01-14', false),
      ev('later', 'published', '2027-01-12', true),
      ev('off', 'cancelled', '2026-12-01', true),
      ev('next', 'published', '2026-12-08', true),
      ev('draft2', 'draft', '2027-03-09', true),
      ev('draft1', 'draft', '2027-02-09', true),
      ev('newer', 'published', '2026-11-10', false),
    ]);
    expect(p.next?.id).toBe('next'); // not the cancelled one before it
    expect(p.drafts.map((e) => e.id)).toEqual(['draft1', 'draft2']);
    expect(p.upcoming.map((e) => e.id)).toEqual(['off', 'later']);
    expect(p.past.map((e) => e.id)).toEqual(['newer', 'old']);
    expect(p.latest?.id).toBe('later');
  });
  it('has no next event when nothing is announced', () => {
    const p = plan([ev('old', 'published', '2026-11-10', false), ev('draft', 'draft', '2026-12-08', true)]);
    expect([p.next, p.latest?.id]).toEqual([null, 'old']);
    expect(plan([])).toMatchObject({ next: null, latest: null, drafts: [], upcoming: [], past: [] });
  });
  it('lists what an event still needs', () => {
    expect(missing(ev('a', 'draft', '2026-12-08', true))).toEqual(['a venue', 'a banner image', 'a Luma link']);
    const venue = { id: 'v', name: 'Fox', address: '', yelp: '', map: '', photoId: null, events: 1 };
    expect(missing(ev('a', 'draft', '2026-12-08', true, { venue, banner: '/media/x', lumaUrl: 'https://luma.com/x' }))).toEqual(['the address']);
  });
});

describe('copy', () => {
  const e = ev('Crafty Fox', 'draft', '2026-12-08', true);
  it('says what each action does in public before it happens', () => {
    expect(confirmCopy('publish', e)).toMatchObject({ title: 'Publish Crafty Fox?', confirm: 'Publish' });
    expect(confirmCopy('publish', e)?.body).toContain('Tuesday, 12/8, 6PM');
    expect(confirmCopy('publish', e, true)).toMatchObject({ confirm: 'Save and publish' });
    expect(confirmCopy('publish', e, true)?.body).toContain('unsaved changes are saved first');
    expect(confirmCopy('publish', { ...e, upcoming: false })?.body).toContain('past events');
    expect(confirmCopy('unpublish', e)?.body).toContain('cancel it instead');
    expect(confirmCopy('cancel', e)).toMatchObject({ danger: true, cancel: 'Keep it on' });
    expect(confirmCopy('delete', e)).toMatchObject({ danger: true, confirm: 'Delete draft' });
    expect(confirmCopy('reinstate', e)?.confirm).toBe('Reinstate');
    expect(confirmCopy('duplicate', e)).toBeNull();
  });
  it('says where a copy landed', () => {
    expect(doneMessage('duplicate', ev('x', 'draft', '2027-01-12', true))).toBe(
      'Copied as a draft for Tuesday, January 12, 2027, the second Tuesday of January. Check the date and choose the bar.',
    );
  });
  it('says where an event stands', () => {
    const tz = 'America/Los_Angeles';
    expect(standing(e, tz)).toBe('A draft: only organizers can see it.');
    expect(standing({ ...e, publishedAt: '2026-11-03T20:00:00Z', updatedAt: '2026-11-21T00:12:00Z' }, tz)).toBe(
      'A draft again: off the site and the feeds. Last saved Nov 20, 2026, 4:12 PM.',
    );
    expect(standing({ ...e, status: 'published', publishedAt: '2026-11-03T20:00:00Z' }, tz)).toBe(
      'On the site, in the feeds and in calendars since Nov 3, 2026, 12:00 PM.',
    );
    expect(standing({ ...e, status: 'cancelled' }, tz)).toMatch(/^Shown as cancelled/);
  });
});

describe('readiness', () => {
  const base: AdminEvent = {
    id: 'e', title: 'Fieldwork', status: 'published', date: '2026-10-06', start: '18:00', end: '20:00', when: 'Tuesday, 10/6, 6PM',
    venue: null, bannerId: null, photoId: null, notes: '', lumaUrl: '', sequence: 0, publishedAt: null, updatedAt: '', url: '', upcoming: true,
  };
  const venue = { id: 'v', name: 'Fieldwork', address: '300 Toni Stone Xing', yelp: '', map: '', photoId: null, events: 2 };

  it('names what is set and what its absence costs', () => {
    expect(readiness(base).map((c) => [c.label, c.state])).toEqual([['Venue', 'missing'], ['Banner', 'missing'], ['Luma', 'missing']]);
    const full = readiness({ ...base, venue, banner: '/media/x?size=thumb', lumaUrl: 'https://luma.com/sfbeer' });
    expect(full).toEqual([
      { label: 'Venue', detail: 'Fieldwork', state: 'ready' },
      { label: 'Address', detail: '300 Toni Stone Xing', state: 'ready' },
      { label: 'Banner', detail: 'A photo leads the page.', state: 'ready' },
      { label: 'Luma', detail: 'luma.com/sfbeer', state: 'ready' },
    ]);
    expect(readiness({ ...base, venue: { ...venue, address: '' } })[1]).toMatchObject({ label: 'Address', state: 'missing' });
  });

  it('agrees with missing() about what is lacking', () => {
    for (const e of [base, { ...base, venue }, { ...base, venue: { ...venue, address: '' }, banner: '/b' }, { ...base, venue, banner: '/b', lumaUrl: 'https://lu.ma/x' }]) {
      expect(readiness(e).filter((c) => c.state === 'missing').length).toBe(missing(e).length);
    }
  });

  it('writes a table date', () => {
    expect(shortDate('2026-11-10')).toBe('Nov 10, 2026');
    expect(shortDate('nope')).toBe('');
  });
});
