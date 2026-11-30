import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ApiKey } from '../../lib/apiKeys';
import ApiKeys from './ApiKeys.svelte';
import ConfirmDialog from './ConfirmDialog.svelte';
import { answer, dialog, notice } from './dialog.svelte';

const secret = 'bm_' + 'A'.repeat(43);
const key = (id: string, name: string, status: ApiKey['status'] = 'active'): ApiKey => ({
  id, name, prefix: 'bm_' + id.padEnd(9, 'x'), scopes: ['events:read', 'venues:read'], createdAt: '2026-11-29T18:00:00Z',
  expiresAt: '2027-02-27T18:00:00Z', lastUsedAt: null, revokedAt: status === 'revoked' ? '2026-11-30T18:00:00Z' : null, status,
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

describe('ApiKeys', () => {
  let apps: Array<ReturnType<typeof mount>> = [];
  let keys: ApiKey[] = [];
  let calls: Call[] = [];

  async function open(isAdmin = false) {
    calls = [];
    vi.stubGlobal('fetch', (url: string, init?: RequestInit) => {
      const c = { url, method: init?.method ?? 'GET', body: init?.body ? JSON.parse(String(init.body)) : undefined };
      calls.push(c);
      if (c.method === 'POST') {
        if (c.body.name === 'Taken') {
          return respond({ error: { code: 'validation', message: 'You already have an active key named "Taken".', fields: { name: 'x' } } }, 400);
        }
        const made = { ...key('k9', c.body.name), scopes: c.body.scopes ?? ['events:read'] };
        keys = [made, ...keys];
        return respond({ key: made, secret }, 201);
      }
      if (c.method === 'DELETE') {
        keys = keys.map((k) => (url.endsWith('/' + k.id) ? { ...k, status: 'revoked', revokedAt: '2026-11-30T18:00:00Z' } : k));
        return respond(keys.find((k) => url.endsWith('/' + k.id)));
      }
      return respond({ items: keys, nextCursor: null });
    });
    document.body.innerHTML = '';
    apps = [mount(ApiKeys, { target: document.body, props: { isAdmin } }), mount(ConfirmDialog, { target: document.body })];
    await settle();
  }
  afterEach(() => {
    apps.forEach((a) => unmount(a));
    apps = [];
    if (dialog.current) answer(false);
    notice.text = '';
    vi.unstubAllGlobals();
  });

  it('lists active keys apart from ended ones, with no secrets', async () => {
    keys = [key('k1', 'Claude Code'), key('k2', 'Old script', 'revoked')];
    await open();
    const headings = [...document.querySelectorAll('h3')].map((h) => h.textContent);
    expect(headings).toEqual(['New key', 'Active', 'Revoked and expired']);
    expect(document.body.textContent).toContain('bm_k1xxxxxxx…');
    expect(document.body.textContent).toContain('Never used');
    expect(document.body.textContent).toContain('Revoked Nov 30, 2026');
    expect(document.querySelectorAll('button.danger').length).toBe(1);
  });

  it('creates a read-only key by default and shows it once, with a copy button', async () => {
    keys = [];
    await open();
    expect(document.body.textContent).toContain('You have no keys yet.');
    button('Create key').click();
    flushSync();
    expect($('#key-name-msg').textContent).toMatch(/Name the key/);
    expect(calls.filter((c) => c.method === 'POST')).toEqual([]);

    const name = $<HTMLInputElement>('#key-name');
    name.value = 'Claude Code';
    name.dispatchEvent(new Event('input', { bubbles: true }));
    button('Create key').click();
    await settle();
    expect(calls.find((c) => c.method === 'POST')).toEqual({
      url: '/api/v1/admin/keys', method: 'POST', body: { name: 'Claude Code', preset: 'read-only', expiresInDays: 90 },
    });
    expect($<HTMLInputElement>('#new-secret').value).toBe(secret);
    expect(document.body.textContent).toContain("You won't see it again.");
    expect(document.body.textContent).not.toContain('--scope project');

    const writeText = vi.fn(() => Promise.resolve());
    vi.stubGlobal('navigator', { clipboard: { writeText } });
    button('Copy').click();
    await settle();
    expect(writeText).toHaveBeenCalledWith(secret);
    expect(document.body.textContent).toContain('Copied.');

    button('Done').click();
    flushSync();
    expect(document.querySelector('#new-secret')).toBeNull();
    expect(document.body.textContent).not.toContain(secret);
  });

  it('chooses scopes, offering organizers:admin to admins only', async () => {
    keys = [];
    await open(false);
    const custom = [...document.querySelectorAll<HTMLInputElement>('input[type=radio]')].find((r) => r.value === 'custom')!;
    custom.click();
    flushSync();
    const boxes = [...document.querySelectorAll<HTMLInputElement>('input[type=checkbox]')];
    expect(boxes.map((b) => b.value)).not.toContain('organizers:admin');
    boxes.find((b) => b.value === 'events:write')!.click();
    const name = $<HTMLInputElement>('#key-name');
    name.value = 'Publisher';
    name.dispatchEvent(new Event('input', { bubbles: true }));
    const days = $<HTMLSelectElement>('#key-days');
    days.value = '30';
    days.dispatchEvent(new Event('change', { bubbles: true }));
    button('Create key').click();
    await settle();
    expect(calls.find((c) => c.method === 'POST')!.body).toEqual({ name: 'Publisher', scopes: ['events:write'], expiresInDays: 30 });

    unmount(apps[0]);
    apps = apps.slice(1);
    apps.unshift(mount(ApiKeys, { target: document.body, props: { isAdmin: true } }));
    await settle();
    [...document.querySelectorAll<HTMLInputElement>('input[type=radio]')].find((r) => r.value === 'custom')!.click();
    flushSync();
    expect([...document.querySelectorAll<HTMLInputElement>('input[type=checkbox]')].map((b) => b.value)).toContain('organizers:admin');
  });

  it('shows a refused name beside the field', async () => {
    keys = [];
    await open();
    const name = $<HTMLInputElement>('#key-name');
    name.value = 'Taken';
    name.dispatchEvent(new Event('input', { bubbles: true }));
    button('Create key').click();
    await settle();
    expect($('#key-name-msg').textContent).toContain('already have an active key');
    expect(name.getAttribute('aria-invalid')).toBe('true');
  });

  it('revokes a key after asking', async () => {
    keys = [key('k1', 'Claude Code')];
    await open();
    button('Revoke').click();
    await settle();
    expect(dialog.current?.title).toBe('Revoke “Claude Code”?');
    answer(true);
    await settle();
    expect(calls.filter((c) => c.method === 'DELETE').map((c) => c.url)).toEqual(['/api/v1/admin/keys/k1']);
    expect(notice.text).toBe('Revoked “Claude Code”.');
    expect(document.body.textContent).toContain('Revoked and expired');
    expect(document.querySelectorAll('button.danger').length).toBe(0);
  });
});
