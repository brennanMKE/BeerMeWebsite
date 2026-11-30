import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { SocialStatus } from '../../lib/social';
import ConfirmDialog from './ConfirmDialog.svelte';
import { answer, dialog, notice } from './dialog.svelte';
import Settings from './Settings.svelte';

const defaults = {
  announce: 'SF Beer this month: {venue}, {date}, {time}.\n{address}\n\n{url}\n\n{hashtags}',
  reminder: 'Tonight: SF Beer at {venue}, {time}.\n{address}\n\n{url}\n\n{hashtags}',
  cancelled: 'Cancelled: SF Beer at {venue} on {date} is off. Sorry!\n\n{url}\n\n{hashtags}',
};
const statusOf = (more: Partial<SocialStatus> = {}): SocialStatus => ({
  enabled: true, dryRun: false, paused: false,
  connections: [{ network: 'bluesky', connected: false }, { network: 'mastodon', connected: false }],
  settings: {
    templates: { ...defaults }, defaults, hashtags: ['sanfrancisco', 'swiftlang'], announceDelayMinutes: 2, reminderTime: '10:00',
    reviewFirst: false, placeholders: ['{title}', '{venue}', '{date}', '{time}', '{address}', '{url}', '{hashtags}'],
  },
  ...more,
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
const button = (text: string, within: ParentNode = document) =>
  [...within.querySelectorAll('button')].find((b) => b.textContent?.trim().startsWith(text))!;
function type(sel: string, value: string) {
  const el = $<HTMLInputElement>(sel);
  el.value = value;
  el.dispatchEvent(new Event('input', { bubbles: true }));
  flushSync();
}

type Call = { url: string; method: string; body: any };

describe('Settings', () => {
  let apps: Array<ReturnType<typeof mount>> = [];
  let status: SocialStatus;
  let calls: Call[] = [];

  async function open(isAdmin = true) {
    calls = [];
    vi.stubGlobal('fetch', (url: string, init?: RequestInit) => {
      const c = { url, method: init?.method ?? 'GET', body: init?.body ? JSON.parse(String(init.body)) : undefined };
      calls.push(c);
      if (url === '/api/v1/admin/locations/sf/social/bluesky' && c.method === 'POST') {
        if (c.body.secret === 'wrong') {
          return respond({ network: 'bluesky', connected: true, account: c.body.account, status: 'error',
            lastError: 'Bluesky refused the handle or app password. Check both, or make a new app password.' });
        }
        return respond({ network: 'bluesky', connected: true, account: c.body.account, status: 'ok', accountName: '@' + c.body.account });
      }
      if (url.endsWith('/social/bluesky/test')) return respond({ network: 'bluesky', connected: true, account: 'sf.beerbeerbeer.me', status: 'ok', accountName: '@sf.beerbeerbeer.me' });
      if (url.endsWith('/social/bluesky') && c.method === 'DELETE') return respond({ network: 'bluesky', connected: false });
      if (url === '/api/v1/admin/social/paused') return respond({ ...status, paused: c.body.paused, pausedBy: c.body.paused ? 'settings' : undefined });
      if (url === '/api/v1/admin/locations/sf/social' && c.method === 'PATCH') {
        return respond(statusOf({ settings: { ...status.settings!, hashtags: c.body.hashtags, templates: { ...defaults, ...c.body.templates } } }));
      }
      if (url === '/api/v1/admin/locations/sf/social') return respond(status);
      return respond({ error: { code: 'internal', message: 'unexpected ' + url } }, 500);
    });
    document.body.innerHTML = '';
    apps = [mount(Settings, { target: document.body, props: { slug: 'sf', isAdmin } }), mount(ConfirmDialog, { target: document.body })];
    await settle();
  }
  afterEach(() => {
    apps.forEach((a) => unmount(a));
    apps = [];
    if (dialog.current) answer(false);
    notice.text = '';
    vi.unstubAllGlobals();
  });

  it('is for admins only', async () => {
    status = statusOf();
    await open(false);
    expect(document.body.textContent).toContain('Only admin organizers can change Settings.');
    expect(calls).toEqual([]);
  });

  it('says when ENCRYPTION_KEY is unset, and turns the account forms off', async () => {
    status = statusOf({ enabled: false, dryRun: true });
    await open();
    expect(document.body.textContent).toContain("ENCRYPTION_KEY isn't set");
    expect(document.body.textContent).toContain('Dry run');
    expect($<HTMLInputElement>('#bluesky-secret').disabled).toBe(true);
  });

  it('connects Bluesky with the handle and app password, and never shows it again', async () => {
    status = statusOf();
    await open();
    expect($<HTMLInputElement>('#bluesky-account').value).toBe('sf.beerbeerbeer.me');
    expect($('label[for="bluesky-secret"]').textContent).toBe('App password');
    expect($<HTMLInputElement>('#bluesky-secret').type).toBe('password');
    const form = $('#bluesky-account').closest('form')!;

    // No password yet: said beside the form, nothing sent.
    button('Save and test', form).click();
    await settle();
    expect(form.textContent).toContain('Paste the app password.');
    expect(document.activeElement?.id).toBe('bluesky-secret');
    expect(calls.filter((c) => c.method === 'POST')).toEqual([]);

    type('#bluesky-secret', 'abcd-efgh-ijkl-mnop');
    button('Save and test', form).click();
    await settle();
    expect(calls.find((c) => c.method === 'POST')).toEqual({
      url: '/api/v1/admin/locations/sf/social/bluesky', method: 'POST', body: { account: 'sf.beerbeerbeer.me', secret: 'abcd-efgh-ijkl-mnop' },
    });
    expect(form.textContent).toContain('Connected as @sf.beerbeerbeer.me.');
    expect($<HTMLInputElement>('#bluesky-secret').value).toBe('');
    expect(form.textContent).toContain('never shown');
    expect(document.body.innerHTML).not.toContain('abcd-efgh');
    expect(notice.text).toBe('Bluesky connected as @sf.beerbeerbeer.me.');

    button('Test connection', form).click();
    await settle();
    expect(calls.at(-1)!.url).toBe('/api/v1/admin/locations/sf/social/bluesky/test');

    button('Disconnect', form).click();
    await settle();
    expect(dialog.current?.title).toBe('Disconnect Bluesky?');
    answer(true);
    await settle();
    expect(calls.at(-1)).toMatchObject({ method: 'DELETE', url: '/api/v1/admin/locations/sf/social/bluesky' });
    expect(form.textContent).toContain('Not connected.');
  });

  it('shows a failed test as the server words it', async () => {
    status = statusOf();
    await open();
    type('#bluesky-secret', 'wrong');
    button('Save and test', $('#bluesky-account').closest('form')!).click();
    await settle();
    expect(document.body.textContent).toContain('the last test failed: Bluesky refused the handle or app password');
  });

  it('pauses after asking, and resumes', async () => {
    status = statusOf();
    await open();
    button('Pause all posting').click();
    await settle();
    expect(dialog.current?.title).toBe('Pause all posting?');
    answer(true);
    await settle();
    expect(calls.at(-1)).toEqual({ url: '/api/v1/admin/social/paused', method: 'POST', body: { paused: true } });
    expect(document.body.textContent).toContain('Paused.');
    button('Resume posting').click();
    await settle();
    expect(calls.at(-1)!.body).toEqual({ paused: false });
    expect(notice.text).toBe('Posting resumed.');
  });

  it('cannot resume over SOCIAL_PAUSED', async () => {
    status = statusOf({ paused: true, pausedBy: 'environment' });
    await open();
    expect(document.body.textContent).toContain('SOCIAL_PAUSED is set on the server');
    expect(button('Resume posting')).toBeUndefined();
  });

  it('checks hashtags and placeholders before saving the templates', async () => {
    status = statusOf();
    await open();
    expect($<HTMLInputElement>('#hashtags').value).toBe('#sanfrancisco #swiftlang');
    type('#hashtags', '#sanfrancisco #swiftlang #beer');
    expect($('#hashtags-msg').textContent).toContain('at most 2');
    type('#hashtags', '#SanFrancisco #SFBeer');
    type('#tmpl-reminder', 'Tonight {venue} {short_url}');
    expect($('#tmpl-reminder-msg').textContent).toContain('{short_url} is not a placeholder');
    button('Save post settings').click();
    await settle();
    expect(document.activeElement?.id).toBe('tmpl-reminder');
    expect(calls.filter((c) => c.method === 'PATCH')).toEqual([]);

    type('#tmpl-reminder', 'Tonight: {venue}, {time}. {url} {hashtags}');
    button('Save post settings').click();
    await settle();
    const patch = calls.find((c) => c.method === 'PATCH')!;
    expect(patch.body.hashtags).toEqual(['sanfrancisco', 'sfbeer']);
    expect(patch.body.templates.reminder).toBe('Tonight: {venue}, {time}. {url} {hashtags}');
    expect(patch.body).toMatchObject({ announceDelayMinutes: 2, reminderTime: '10:00', reviewFirst: false });
    expect(notice.text).toContain('Post settings saved.');
  });
});
