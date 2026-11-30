import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { Event, LocationPage } from '../lib/types';
import LocationView from './Location.svelte';

function ev(id: string, title: string, startsAt: string, more: Partial<Event> = {}): Event {
  return {
    id, title, status: 'published', startsAt, endsAt: startsAt.replace('T18', 'T20'), when: 'Tuesday, 10/6, 6PM',
    date: 'Tuesday, October 6, 2026', timeRange: '6:00 – 8:00 PM', ics: `/sf/events/${id}.ics`,
    venue: { name: title, address: '300 Toni Stone Xing', yelp: 'https://www.yelp.com/biz/' + id, map: 'https://maps.apple.com/?q=' + id },
    ...more,
  };
}

const image = (name: string) => ({ thumb: `/media/${name}?size=thumb`, card: `/media/${name}?size=card`, banner: `/media/${name}?size=banner`, alt: name });

function pageOf(next: Event | null, upcoming: Event[], past: Event[]): LocationPage {
  return {
    location: {
      slug: 'sf', name: 'SF Beer', city: 'San Francisco', description: 'A monthly social.', timeZone: 'America/Los_Angeles',
      url: 'https://x/sf/', bluesky: 'https://bsky.app/profile/sf.beerbeerbeer.me', profile: image('profile'),
      feeds: { ical: 'https://x/sf/ical', webcal: 'webcal://x/sf/ical', rss: 'https://x/sf/rss', atom: 'https://x/sf/atom' },
    },
    featured: next ?? past[0] ?? null, next, upcoming, past,
  };
}

const text = (sel: string) => document.querySelector(sel)?.textContent?.replace(/\s+/g, ' ').trim();

describe('Location', () => {
  let app: ReturnType<typeof mount> | null = null;
  function open(page: LocationPage, now = '2026-10-01T09:00:00-07:00') {
    vi.useFakeTimers({ now: new Date(now) });
    document.body.innerHTML = '';
    app = mount(LocationView, { target: document.body, props: { page } });
    flushSync();
  }
  afterEach(() => {
    if (app) unmount(app);
    app = null;
    vi.useRealTimers();
  });

  it('leads with the next bar, its day and how soon', () => {
    const next = ev('fw', 'Fieldwork', '2026-10-06T18:00:00-07:00', { banner: image('fw-banner') });
    const after = ev('cf', 'Crafty Fox', '2026-11-10T18:00:00-08:00');
    open(pageOf(next, [next, after], [ev('mars', 'Mars Bar', '2026-06-23T18:00:00-07:00')]));

    expect(text('h1')).toBe('SF Beer');
    expect(text('#next-heading')).toBe('Fieldwork');
    expect(text('.soon')).toBe('In 5 days');
    expect(text('.when')).toBe('Tue, Oct 6 · 6:00 – 8:00 PM');
    expect(document.querySelector('.hero .photo')?.getAttribute('src')).toBe('/media/fw-banner?size=banner');

    // Without a Luma link, the calendar is the main button.
    const buttons = [...document.querySelectorAll('.actions a')];
    expect(buttons.map((b) => b.textContent)).toEqual(['Add to calendar', 'Yelp', 'Map']);
    expect(buttons[0].classList.contains('primary')).toBe(true);
    expect(buttons[0].getAttribute('href')).toBe('/sf/events/fw.ics');
    expect(document.querySelector('.where a')?.getAttribute('href')).toBe('https://maps.apple.com/?q=fw');

    // The next event is not repeated under "After that".
    expect(text('#later-heading')).toBe('After that');
    const rows = [...document.querySelectorAll('.rows li')];
    expect(rows.length).toBe(1);
    expect(rows[0].textContent?.replace(/\s+/g, ' ')).toContain('Nov 10 Crafty Fox Tue · 6 PM · 300 Toni Stone Xing');
    expect(rows[0].querySelector('.add')?.getAttribute('aria-label')).toBe('Add Crafty Fox to your calendar');

    // Feeds: one labelled Subscribe, the rest as text links.
    const feeds = [...document.querySelectorAll('.subscribe a')];
    expect(feeds.map((a) => a.textContent)).toEqual(['Subscribe', 'RSS', 'Atom', 'Bluesky']);
    expect(feeds[0].getAttribute('href')).toBe('webcal://x/sf/ical');
  });

  it('puts RSVP on Luma first when the event has a link', () => {
    const next = ev('fw', 'Fieldwork', '2026-10-06T18:00:00-07:00', { luma: 'https://luma.com/sfbeer', notes: 'Back patio.' });
    open(pageOf(next, [next], []), '2026-10-06T12:00:00-07:00');
    const buttons = [...document.querySelectorAll('.actions a')];
    expect(buttons.map((b) => b.textContent)).toEqual(['RSVP on Luma', 'Add to calendar', 'Yelp', 'Map']);
    expect(buttons.map((b) => b.classList.contains('primary'))).toEqual([true, false, false, false]);
    expect(text('.soon')).toBe('Tonight');
    expect(text('.notes')).toBe('Back patio.');
    expect(document.querySelector('#later-heading')).toBeNull();
    expect(document.querySelector('#past-heading')).toBeNull();
  });

  it('says so when nothing is announced, and offers the calendar', () => {
    const cancelled = ev('x', 'Called Off', '2026-11-17T18:00:00-08:00', { status: 'cancelled' });
    const last = ev('cf', 'Crafty Fox', '2026-11-10T18:00:00-08:00', { banner: image('cf-banner') });
    open(pageOf(null, [], [cancelled, last]), '2026-11-29T12:00:00-08:00');

    expect(text('#next-heading')).toBe('To be announced');
    expect(document.querySelector('.soon')).toBeNull();
    // The last night that happened, not the cancelled one.
    expect(text('.last')).toBe('Last time: Crafty Fox, Nov 10');
    expect(text('.sheet')).toContain('The next one will be announced soon.');
    expect(document.querySelector('.sheet .btn.primary')?.getAttribute('href')).toBe('webcal://x/sf/ical');
    expect(document.querySelector('.subscribe')).toBeNull();
    expect(document.querySelector('.actions')).toBeNull();
  });

  it('logs past bars as tiles, tinted when there is no picture', () => {
    const past = [
      ev('cf', 'Crafty Fox', '2026-11-10T18:00:00-08:00', { banner: image('cf-banner') }),
      ev('td', 'Trick Dog', '2025-01-14T19:00:00-08:00', { venue: { name: 'Trick Dog', address: '3010 20th St' } }),
      ...Array.from({ length: 6 }, (_, i) => ev('p' + i, 'Bar ' + i, `2024-0${i + 1}-09T18:00:00-08:00`, i === 0 ? { status: 'cancelled' } : {})),
    ];
    open(pageOf(null, [], past), '2026-11-29T12:00:00-08:00');

    expect(text('#past-heading')).toBe("Where we've been · 8");
    let tiles = [...document.querySelectorAll('.log li')];
    expect(tiles.length).toBe(6);
    expect(tiles[0].querySelector('a')?.getAttribute('href')).toBe('https://www.yelp.com/biz/cf');
    expect(tiles[0].querySelector('img')?.getAttribute('src')).toBe('/media/cf-banner?size=card');
    expect(tiles[0].textContent).toContain('Nov 10, 2026');
    // No banner and no links: a tinted tile with the name, and not a link.
    expect(tiles[1].querySelector('img')).toBeNull();
    expect(tiles[1].querySelector('a')).toBeNull();
    expect(tiles[1].querySelector('.initial')?.textContent).toBe('T');
    expect(tiles[1].textContent).toContain('Trick Dog');
    expect(tiles[2].textContent).toContain('cancelled');

    [...document.querySelectorAll('button')].find((b) => b.textContent === 'Show all 8')!.click();
    flushSync();
    tiles = [...document.querySelectorAll('.log li')];
    expect(tiles.length).toBe(8);
    expect([...document.querySelectorAll('button')].some((b) => b.textContent?.startsWith('Show all'))).toBe(false);
  });
});
