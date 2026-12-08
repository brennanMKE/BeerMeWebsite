import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import type { JoinView } from '../lib/types';
import Join from './Join.svelte';

describe('Join', () => {
  let app: ReturnType<typeof mount> | null = null;
  afterEach(() => {
    if (app) unmount(app);
    app = null;
    document.body.innerHTML = '';
  });
  function show(join: JoinView) {
    app = mount(Join, { target: document.body, props: { join } });
    flushSync();
    return document.body.textContent ?? '';
  }
  const invite = { inviter: 'Brennan', note: 'For Ada', isAdmin: false };

  it('asks a signed-out person to create an account or sign in, coming back to /join', () => {
    const text = show({ state: 'signin', invite, signInEnabled: true });
    expect(text).toContain('Brennan invited you to organize SF Beer');
    expect(text).toContain('For Ada');
    const links = [...document.querySelectorAll('a')].map((a) => a.getAttribute('href'));
    expect(links).toContain('/auth/login?prompt=create&return_to=/join');
    expect(links).toContain('/auth/login?return_to=/join');
  });

  it('lets a signed-in person join with a post to /join', () => {
    show({ state: 'ready', invite: { ...invite, isAdmin: true }, name: 'Ada', signInEnabled: true });
    expect(document.body.textContent).toContain('as an admin');
    const form = document.querySelector('form[action="/join"]') as HTMLFormElement;
    expect(form.method).toBe('post');
    expect(form.textContent).toContain('Join as an organizer');
  });

  it('explains a link that no longer works, and an organizer who is already in', () => {
    expect(show({ state: 'invalid', signInEnabled: true })).toContain("doesn't work");
    unmount(app!);
    expect(show({ state: 'already', invite, name: 'Ada', signInEnabled: true })).toContain('still unused');
    expect(document.querySelector('form[action="/join"]')).toBeNull();
  });

  it('never shows an email address', () => {
    for (const state of ['signin', 'ready', 'already', 'taken', 'invalid', 'unavailable'] as const) {
      expect(show({ state, invite, name: 'Ada', signInEnabled: true })).not.toContain('@');
      unmount(app!);
      app = null;
    }
  });
});
