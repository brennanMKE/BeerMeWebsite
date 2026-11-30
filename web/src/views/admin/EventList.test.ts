import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { AdminEvent } from '../../lib/adminApi';
import ConfirmDialog from './ConfirmDialog.svelte';
import { answer, dialog, notice } from './dialog.svelte';
import EventList from './EventList.svelte';
import { navigate } from './router.svelte';

function ev(id: string, status: AdminEvent['status'], date: string, upcoming: boolean): AdminEvent {
  return {
    id, title: 'Bar ' + id, status, date, start: '18:00', end: '20:00', when: 'Tuesday, 12/8, 6PM', venue: null, bannerId: null,
    photoId: null, notes: '', lumaUrl: '', sequence: 0, publishedAt: null, updatedAt: '', url: 'https://x/sf/#event-' + id, upcoming,
  };
}

function respond(body: unknown, status = 200) {
  return Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }));
}

window.scrollTo = () => {}; // jsdom has none
const tick = () => new Promise((r) => setTimeout(r, 0));
async function settle() {
  for (let i = 0; i < 4; i++) await tick();
  flushSync();
}
const button = (text: string) => [...document.querySelectorAll('button')].find((b) => b.textContent?.trim().startsWith(text));

describe('EventList', () => {
  let apps: Array<ReturnType<typeof mount>> = [];
  let posts: string[] = [];
  let social: unknown[] = [];
  /** Mounts the list over a changing set of events; `fail` makes the first load fail. */
  async function open(events: AdminEvent[], act: (url: string) => AdminEvent | null = () => null, fail = false) {
    posts = [];
    vi.stubGlobal('fetch', (url: string, init?: RequestInit) => {
      if (init?.method === 'POST') {
        posts.push(url);
        const result = act(url);
        return result ? respond(result, 201) : respond({ error: { code: 'conflict', message: "A published event can't be published." } }, 409);
      }
      if (fail) {
        fail = false;
        return respond({ error: { code: 'internal', message: 'Something went wrong. Nothing was saved.' } }, 500);
      }
      if (url.includes('/social-posts')) return respond({ items: social });
      if (!url.includes('/events')) return respond({ id: 'l', slug: 'sf', name: 'SF Beer', timeZone: 'America/Los_Angeles' });
      return respond({ items: events, nextCursor: null });
    });
    document.body.innerHTML = '';
    await navigate('/admin/events', true);
    apps = [mount(EventList, { target: document.body, props: { slug: 'sf' } }), mount(ConfirmDialog, { target: document.body })];
    await settle();
  }
  afterEach(() => {
    apps.forEach((a) => unmount(a));
    apps = [];
    social = [];
    if (dialog.current) answer(false);
    notice.text = '';
    vi.unstubAllGlobals();
  });

  it('leads with the next event and offers to plan the month after', async () => {
    const past = Array.from({ length: 8 }, (_, i) => ev('p' + i, 'published', `2026-0${i + 1}-13`, false));
    const copyOf = { ...ev('copy', 'draft', '2027-01-12', true) };
    await open([ev('next', 'published', '2026-12-08', true), ...past], (url) => (url.endsWith('/next/duplicate') ? copyOf : null));

    const next = document.querySelector('.next')!;
    expect(next.textContent).toContain('Next on the site');
    expect(next.querySelector('.next-title')?.textContent).toBe('Bar next');
    expect(next.textContent).toContain('Still needs a venue, a banner image and a Luma link.');
    expect(next.querySelector('a[target=_blank]')?.getAttribute('href')).toBe('https://x/sf/#event-next');

    // Readiness, line by line, from the event itself; no posts are queued.
    const checks = [...next.querySelectorAll('.checks li')].map((li) => li.textContent?.replace(/\s+/g, ' ').trim());
    expect(checks).toEqual([
      'Venue No venue chosen yet. missing',
      "Banner None, so the page falls back to the location's banner. missing",
      'Luma No link, so the page has no RSVP button. missing',
      'Social posts None queued for this event. none',
    ]);

    // Past events are kept short until asked for.
    expect(document.querySelectorAll('.rows tbody tr').length).toBe(6);
    button('Show all 8 past events')!.click();
    flushSync();
    expect(document.querySelectorAll('.rows tbody tr').length).toBe(8);

    button('Plan next month')!.click();
    await settle();
    expect(posts).toEqual(['/api/v1/admin/events/next/duplicate']);
    expect(location.pathname).toBe('/admin/events/copy');
    expect(notice.text).toContain('Copied as a draft for Tuesday, January 12, 2027, the second Tuesday of January.');
  });

  it('says when nothing is announced and publishes a draft from its row', async () => {
    const events = [ev('d', 'draft', '2026-12-08', true), ev('old', 'published', '2026-11-10', false)];
    await open(events, (url) => {
      if (!url.endsWith('/d/publish')) return null;
      events[0] = { ...events[0], status: 'published' };
      return events[0];
    });
    expect(document.querySelector('.next')?.textContent).toContain('Nothing is announced.');
    expect(document.querySelector('.next')?.textContent).toContain('There is a draft below');
    expect(button('Plan next month')).toBeUndefined(); // a draft is already under way

    button('Publish…')!.click();
    await settle();
    expect(document.querySelector('#confirm-title')?.textContent).toBe('Publish Bar d?');
    expect(posts).toEqual([]);
    (document.querySelector('dialog button.primary') as HTMLButtonElement).click();
    await settle();
    expect(posts).toEqual(['/api/v1/admin/events/d/publish']);
    expect(document.querySelector('.next-title')?.textContent).toBe('Bar d');
    expect(notice.text).toMatch(/^Published\./);
  });

  it("shows the next event's social posts when the server has them", async () => {
    social = [
      { id: 'a', eventId: 'next', kind: 'announce', network: 'bluesky', body: '', state: 'sent', scheduledAt: null, sentAt: '2026-11-24T18:02:00-08:00', attempts: 1, length: 0, limit: 300, updatedAt: '' },
      { id: 'r', eventId: 'next', kind: 'reminder', network: 'bluesky', body: '', state: 'scheduled', scheduledAt: '2026-12-08T10:00:00-08:00', attempts: 0, length: 0, limit: 300, updatedAt: '' },
    ];
    const full = { ...ev('next', 'published', '2026-12-08', true), banner: '/media/b?size=thumb', lumaUrl: 'https://luma.com/sfbeer',
      venue: { id: 'v', name: 'Zam Zam', address: '1633 Haight St', yelp: '', map: '', photoId: null, events: 1 } };
    await open([full]);
    const checks = [...document.querySelectorAll('.checks li')].map((li) => li.textContent?.replace(/\s+/g, ' ').trim());
    expect(checks).toEqual([
      'Venue Zam Zam ready',
      'Address 1633 Haight St ready',
      'Banner A photo leads the page. ready',
      'Luma luma.com/sfbeer ready',
      'Bluesky Announcement: sent Tue, Nov 24, 6:02 PM. Day-of reminder: sends Tue, Dec 8, 10:00 AM. scheduled',
    ]);
    expect(document.querySelector('.next')?.textContent).not.toContain('Still needs');
  });

  it('has an empty state, and a way to retry a failed load', async () => {
    await open([], undefined, true);
    expect(document.querySelector('[role=alert]')?.textContent).toBe('Something went wrong. Nothing was saved.');
    button('Try again')!.click();
    await settle();
    expect(document.querySelector('[role=alert]')).toBeNull();
    expect(document.querySelector('.empty')?.textContent).toContain('No events yet.');
    expect(document.querySelector('.empty a')?.getAttribute('href')).toBe('/admin/events/new');
  });
});
