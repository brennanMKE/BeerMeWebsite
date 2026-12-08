import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { Invite, OrganizerRow } from '../../lib/organizers';
import ConfirmDialog from './ConfirmDialog.svelte';
import Organizers from './Organizers.svelte';
import { answer, dialog, notice } from './dialog.svelte';

const link = 'https://www.beerbeerbeer.me/join/' + 'c'.repeat(32);
const org = (id: string, name: string, extra: Partial<OrganizerRow> = {}): OrganizerRow => ({
  id, name, isAdmin: false, status: 'active', createdAt: '2026-11-01T18:00:00Z', lastSignInAt: '2026-11-30T18:00:00Z', ...extra,
});
const inv = (id: string, note: string, extra: Partial<Invite> = {}): Invite => ({
  id, note, isAdmin: false, createdBy: 'Brennan', createdAt: '2026-12-01T18:00:00Z', expiresAt: '2026-12-08T18:00:00Z', status: 'open', ...extra,
});

function respond(body: unknown, status = 200) {
  return Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }));
}
const tick = () => new Promise((r) => setTimeout(r, 0));
async function settle() {
  for (let i = 0; i < 4; i++) await tick();
  flushSync();
}
const button = (text: string) => [...document.querySelectorAll('button')].find((b) => b.textContent?.trim().startsWith(text))!;
const $ = <T extends HTMLElement>(sel: string) => document.querySelector(sel) as T;

type Call = { url: string; method: string; body: any };

describe('Organizers', () => {
  let apps: Array<ReturnType<typeof mount>> = [];
  let organizers: OrganizerRow[] = [];
  let invites: Invite[] = [];
  let calls: Call[] = [];

  async function open() {
    calls = [];
    vi.stubGlobal('fetch', (url: string, init?: RequestInit) => {
      const c = { url, method: init?.method ?? 'GET', body: init?.body ? JSON.parse(String(init.body)) : undefined };
      calls.push(c);
      if (c.method === 'POST') {
        const made = inv('i9', c.body.note, { isAdmin: !!c.body.isAdmin });
        invites = [made, ...invites];
        return respond({ invite: made, url: link }, 201);
      }
      if (c.method === 'DELETE' && url.includes('/invites/')) {
        invites = invites.map((i) => (url.endsWith('/' + i.id) ? { ...i, status: 'revoked' } : i));
        return respond(invites.find((i) => url.endsWith('/' + i.id)));
      }
      if (c.method === 'DELETE') {
        organizers = organizers.map((o) => (url.endsWith('/' + o.id) ? { ...o, status: 'disabled' } : o));
        return respond({ id: 'x', result: 'disabled' });
      }
      return respond({ items: url.includes('/invites') ? invites : organizers, nextCursor: null });
    });
    document.body.innerHTML = '';
    apps = [mount(Organizers, { target: document.body, props: { meId: 'me' } }), mount(ConfirmDialog, { target: document.body })];
    await settle();
  }
  afterEach(() => {
    apps.forEach((a) => unmount(a));
    apps = [];
    if (dialog.current) answer(false);
    notice.text = '';
    vi.unstubAllGlobals();
  });

  it('lists organizers and invites by name, never by address, and never offers to remove you', async () => {
    organizers = [org('me', 'Brennan', { isAdmin: true }), org('o2', 'Ada'), org('o3', 'Old', { status: 'disabled' })];
    invites = [inv('i1', 'Grace'), inv('i2', 'Linus', { status: 'used', usedBy: 'Linus T', usedAt: '2026-12-02T18:00:00Z' })];
    await open();
    const headings = [...document.querySelectorAll('h3')].map((h) => h.textContent);
    expect(headings).toEqual(['New invite', 'Open invites', 'Organizers', 'Removed organizers and past invites']);
    const text = document.body.textContent!;
    expect(text).toContain('Brennan');
    expect(text).toContain('(you)');
    expect(text).toContain('Used by Linus T');
    expect(text).not.toContain('@');
    expect(button('Remove').textContent).toContain('Ada');
    expect([...document.querySelectorAll('button')].filter((b) => b.textContent?.startsWith('Remove')).length).toBe(1);
  });

  it('makes a link, shows it once with a copy button', async () => {
    organizers = [org('me', 'Brennan', { isAdmin: true })];
    invites = [];
    await open();
    const note = $<HTMLInputElement>('#invite-note');
    note.value = 'ada@example.com';
    note.dispatchEvent(new Event('input', { bubbles: true }));
    button('Create invite link').click();
    flushSync();
    expect($('#invite-note-msg').textContent).toMatch(/rather than giving an email address/);
    expect(calls.filter((c) => c.method === 'POST')).toEqual([]);

    note.value = 'Ada';
    note.dispatchEvent(new Event('input', { bubbles: true }));
    ($<HTMLInputElement>('input[type=checkbox]')).click();
    const days = $<HTMLSelectElement>('#invite-days');
    days.value = '14';
    days.dispatchEvent(new Event('change', { bubbles: true }));
    button('Create invite link').click();
    await settle();
    expect(calls.find((c) => c.method === 'POST')).toEqual({
      url: '/api/v1/admin/invites', method: 'POST', body: { note: 'Ada', isAdmin: true, days: 14 },
    });
    expect($<HTMLInputElement>('#new-link').value).toBe(link);

    const writeText = vi.fn(() => Promise.resolve());
    vi.stubGlobal('navigator', { clipboard: { writeText } });
    button('Copy').click();
    await settle();
    expect(writeText).toHaveBeenCalledWith(link);
    button('Done').click();
    flushSync();
    expect(document.body.textContent).not.toContain(link);
  });

  it('revokes an invite after asking', async () => {
    organizers = [org('me', 'Brennan', { isAdmin: true })];
    invites = [inv('i1', 'Grace')];
    await open();
    button('Revoke').click();
    flushSync();
    expect(dialog.current?.title).toContain('Grace');
    answer(true);
    await settle();
    expect(calls.find((c) => c.method === 'DELETE')!.url).toBe('/api/v1/admin/invites/i1');
    expect(notice.text).toBe('Invite revoked.');
    expect(document.body.textContent).toContain('Revoked');
  });
});
