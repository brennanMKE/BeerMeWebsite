import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { AdminEvent } from '../../lib/adminApi';
import type { Post } from '../../lib/social';
import ConfirmDialog from './ConfirmDialog.svelte';
import { answer, dialog, notice } from './dialog.svelte';
import SocialPosts from './SocialPosts.svelte';

const ID = '11111111-1111-4111-8111-111111111111';
const event = {
  id: ID, title: 'Crafty Fox', status: 'published', date: '2026-12-08', start: '18:00', end: '20:00', when: 'Tuesday, 12/8, 6PM',
  venue: null, bannerId: null, photoId: null, notes: '', lumaUrl: '', sequence: 1, publishedAt: '2026-11-29T18:00:00Z',
  updatedAt: '2026-11-29T18:00:00Z', url: 'https://www.beerbeerbeer.me/sf/#event-' + ID, upcoming: true,
} as AdminEvent;

const post = (id: string, more: Partial<Post>): Post => ({
  id, eventId: ID, kind: 'announce', network: 'bluesky', body: 'SF Beer this month: Crafty Fox. #sanfrancisco', state: 'scheduled',
  scheduledAt: '2026-12-01T18:02:00Z', attempts: 0, length: 44, limit: 300, updatedAt: '', ...more,
});

function respond(body: unknown, status = 200) {
  return Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }));
}
const tick = () => new Promise((r) => setTimeout(r, 0));
async function settle() {
  for (let i = 0; i < 4; i++) await tick();
  flushSync();
}
const $ = <T extends HTMLElement>(sel: string) => document.querySelector(sel) as T;
const buttons = (text: string) => [...document.querySelectorAll('button')].filter((b) => b.textContent?.trim().startsWith(text));
function type(sel: string, value: string) {
  const el = $<HTMLTextAreaElement>(sel);
  el.value = value;
  el.dispatchEvent(new Event('input', { bubbles: true }));
  flushSync();
}

type Call = { url: string; method: string; body: any };

describe('SocialPosts', () => {
  let apps: Array<ReturnType<typeof mount>> = [];
  let posts: Post[] = [];
  let calls: Call[] = [];

  async function open() {
    calls = [];
    vi.stubGlobal('fetch', (url: string, init?: RequestInit) => {
      const c = { url, method: init?.method ?? 'GET', body: init?.body ? JSON.parse(String(init.body)) : undefined };
      calls.push(c);
      const id = url.match(/social-posts\/([^/]+)/)?.[1];
      const p = posts.find((x) => x.id === id);
      if (c.method === 'PATCH' && p) return respond({ ...p, ...c.body, edited: true });
      if (url.endsWith('/send') && p) return respond({ ...p, state: 'scheduled', scheduledAt: new Date().toISOString() });
      if (url.endsWith('/skip') && p) return respond({ ...p, state: 'cancelled', lastError: 'Skipped.' });
      if (url.endsWith('/social-posts')) return respond({ items: posts, nextCursor: null });
      return respond({ error: { code: 'internal', message: 'unexpected ' + url } }, 500);
    });
    document.body.innerHTML = '';
    apps = [mount(SocialPosts, { target: document.body, props: { event, timeZone: 'America/Los_Angeles' } }), mount(ConfirmDialog, { target: document.body })];
    await settle();
  }
  afterEach(() => {
    apps.forEach((a) => unmount(a));
    apps = [];
    if (dialog.current) answer(false);
    notice.text = '';
    vi.unstubAllGlobals();
  });

  it('lists each network with its state, time and, once sent, the link', async () => {
    posts = [
      post('p1', { state: 'sent', sentAt: '2026-12-01T18:02:00Z', remoteUrl: 'https://bsky.app/profile/sf.beerbeerbeer.me/post/3k', stale: true }),
      post('p2', { network: 'mastodon', limit: 500 }),
      post('p3', { kind: 'reminder', state: 'cancelled', lastError: 'Skipped.' }),
    ];
    await open();
    const headings = [...document.querySelectorAll('h4')].map((h) => h.textContent);
    expect(headings).toEqual(['Bluesky · Announcement', 'Mastodon · Announcement']);
    expect(document.body.textContent).toContain('Sent Tue, Dec 1, 10:02 AM');
    expect(document.body.textContent).toContain('Sends Tue, Dec 1, 10:02 AM');
    const link = $<HTMLAnchorElement>('a[href^="https://bsky.app"]');
    expect(link.textContent).toBe('View on Bluesky');
    expect(document.body.textContent).toContain('It is not posted again');
    // A sent post can't be edited; the scheduled one can, with a label.
    expect(document.querySelector('#post-p1')).toBeNull();
    expect($('label[for="post-p2"]').textContent).toBe('Text for Mastodon');
    expect($('summary').textContent).toBe('Not sent (1)');
  });

  it('counts the text live against the network limit and saves it', async () => {
    posts = [post('p1', {})];
    await open();
    expect($('#post-p1-count').textContent?.trim()).toBe('45 / 300');
    type('#post-p1', '🍺'.repeat(301));
    expect($('#post-p1-count').textContent).toContain('301 / 300');
    expect($('#post-p1-count').textContent).toContain("1 over Bluesky's limit");
    expect($('#post-p1').getAttribute('aria-invalid')).toBe('true');
    expect(buttons('Save text')[0].disabled).toBe(true);
    expect(buttons('Send now')[0].disabled).toBe(true);

    type('#post-p1', 'Crafty Fox tonight 🍺 #sanfrancisco');
    expect($('#post-p1-count').textContent?.trim()).toBe('34 / 300');
    buttons('Save text')[0].click();
    await settle();
    expect(calls.find((c) => c.method === 'PATCH')).toEqual({
      url: '/api/v1/admin/social-posts/p1', method: 'PATCH', body: { body: 'Crafty Fox tonight 🍺 #sanfrancisco' },
    });
    expect(notice.text).toBe('Bluesky announcement saved.');
  });

  it('asks before sending now and before skipping', async () => {
    posts = [post('p1', {}), post('p2', { network: 'mastodon', limit: 500 })];
    await open();
    buttons('Send now')[0].click();
    await settle();
    expect(dialog.current?.title).toBe('Post to Bluesky now?');
    answer(false);
    await settle();
    expect(calls.some((c) => c.url.endsWith('/send'))).toBe(false);

    buttons('Send now')[0].click();
    await settle();
    answer(true);
    await settle();
    expect(calls.filter((c) => c.method === 'POST').map((c) => c.url)).toEqual(['/api/v1/admin/social-posts/p1/send']);
    expect(notice.text).toBe('Bluesky announcement is on its way.');

    buttons('Skip')[1].click();
    await settle();
    expect(dialog.current?.title).toBe('Skip the Mastodon announcement?');
    expect(dialog.current?.danger).toBe(true);
    answer(true);
    await settle();
    expect(calls.some((c) => c.url === '/api/v1/admin/social-posts/p2/skip')).toBe(true);
    expect([...document.querySelectorAll('h4')].map((h) => h.textContent)).toEqual(['Bluesky · Announcement']);
  });

  it('says what publishing will do when there are no posts', async () => {
    posts = [];
    await open();
    expect(document.body.textContent).toContain('No posts waiting or sent');
  });
});
