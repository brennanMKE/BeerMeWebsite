<script lang="ts">
  import { onMount, tick } from 'svelte';
  import type { Me } from '../lib/types';
  import './admin/admin.css';
  import ConfirmDialog from './admin/ConfirmDialog.svelte';
  import EventEditor from './admin/EventEditor.svelte';
  import EventList from './admin/EventList.svelte';
  import Notice from './admin/Notice.svelte';
  import ApiKeys from './admin/ApiKeys.svelte';
  import Docs from './admin/Docs.svelte';
  import Organizers from './admin/Organizers.svelte';
  import Settings from './admin/Settings.svelte';
  import { link, route } from './admin/router.svelte';
  import { flash } from './admin/dialog.svelte';

  let { me }: { me: Me } = $props();
  // A name only, never an email address (the server sends none).
  const who = $derived(me.name || me.organizer?.displayName || 'an organizer');
  // One location today; the editor is written per location for later ones.
  const slug = 'sf';
  const page = $derived.by(() => {
    const m = /^\/admin\/events\/([^/]+)\/?$/.exec(route.path);
    if (m) return { kind: 'event' as const, id: m[1] === 'new' ? null : m[1] };
    if (/^\/admin\/keys\/?$/.test(route.path)) return { kind: 'keys' as const, id: null };
    if (/^\/admin\/docs\/?$/.test(route.path)) return { kind: 'docs' as const, id: null };
    if (/^\/admin\/settings\/?$/.test(route.path)) return { kind: 'settings' as const, id: null };
    if (/^\/admin\/organizers\/?$/.test(route.path)) return { kind: 'organizers' as const, id: null };
    return { kind: 'list' as const, id: null };
  });
  const labels = { event: 'Event', list: 'Events', keys: 'API keys', docs: 'Docs', settings: 'Settings', organizers: 'Organizers' };

  // Coming back from the join page (/admin?joined=…): say so once.
  onMount(() => {
    const joined = new URLSearchParams(location.search).get('joined');
    if (joined && me.organizer) {
      flash(joined === 'made_admin' ? "You're an admin now." : 'Welcome! You’re an organizer now.');
      history.replaceState(history.state, '', location.pathname);
    }
  });

  // Going to another screen moves keyboard and screen-reader focus to it,
  // as a page load would.
  let panel = $state<HTMLElement | null>(null);
  let first = true;
  $effect(() => {
    void route.path;
    if (first) {
      first = false;
      return;
    }
    tick().then(() => panel?.focus());
  });
</script>

<div class="admin">
  <header class="app-header">
    <div class="inner">
      <div class="top">
        <h1>SF Beer <span>· Organizers</span></h1>
        <div class="account">
          <a href="/sf/">View the site</a>
          {#if me.signedIn}
            {#if me.accountsUrl}<a href={me.accountsUrl}>Your account</a>{/if}
            <form method="post" action="/auth/logout"><button type="submit" class="button small">Sign out</button></form>
          {/if}
        </div>
      </div>
      {#if me.signedIn && me.organizer}
        <nav class="tabs" aria-label="Organizers">
          <a href="/admin/events" onclick={link} aria-current={page.kind === 'list' || page.kind === 'event' ? 'page' : undefined}>Events</a>
          <a href="/admin/keys" onclick={link} aria-current={page.kind === 'keys' ? 'page' : undefined}>API keys</a>
          <a href="/admin/docs" onclick={link} aria-current={page.kind === 'docs' ? 'page' : undefined}>Docs</a>
          {#if me.organizer.isAdmin}
            <a href="/admin/organizers" onclick={link} aria-current={page.kind === 'organizers' ? 'page' : undefined}>Organizers</a>
            <a href="/admin/settings" onclick={link} aria-current={page.kind === 'settings' ? 'page' : undefined}>Settings</a>
          {/if}
        </nav>
      {/if}
    </div>
  </header>

  <main class="body" class:wide={page.kind === 'event'}>
    {#if !me.signInEnabled}
      <p>Sign-in isn't set up on this server.</p>
    {:else if !me.signInReady}
      <p>Sign-in is unavailable right now. Try again in a minute.</p>
    {:else if !me.signedIn}
      <div class="card gate">
        <p>Organizers sign in with a passkey through Beer Beer Beer Me accounts.</p>
        <a class="button primary" href="/auth/login?return_to=/admin">Sign in</a>
      </div>
    {:else if me.organizer}
      <p class="who">
        {#if me.avatar}<span class="avatar" aria-hidden="true">{me.avatar}</span>{/if}
        Signed in as <strong>{who}</strong>
        {#if me.organizer.isAdmin}<span class="tag">Admin</span>{/if}
      </p>
      <section
        class="panel"
        class:card={page.kind === 'keys' || page.kind === 'docs' || page.kind === 'settings' || page.kind === 'organizers'}
        tabindex="-1"
        aria-label={labels[page.kind]}
        bind:this={panel}
      >
        {#key page.kind + (page.id ?? '')}
          {#if page.kind === 'event'}
            <EventEditor {slug} id={page.id} />
          {:else if page.kind === 'settings'}
            <Settings {slug} isAdmin={me.organizer.isAdmin} />
          {:else if page.kind === 'organizers' && me.organizer.isAdmin}
            <Organizers meId={me.organizer.id} />
          {:else if page.kind === 'docs'}
            <Docs />
          {:else if page.kind === 'keys'}
            <ApiKeys isAdmin={me.organizer.isAdmin} />
          {:else}
            <EventList {slug} />
          {/if}
        {/key}
      </section>
      <ConfirmDialog />
      <Notice />
    {:else}
      <div class="card gate">
        <p class="who">Signed in as <strong>{who}</strong>.</p>
        <p>This account isn't an organizer for SF Beer. Ask an organizer to invite you, then sign in again.</p>
      </div>
    {/if}
  </main>
</div>

<style>
  /* The header runs the width of the window; what is under it is a column. */
  .app-header {
    border-bottom: 1px solid var(--border);
    background: var(--surface);
  }
  .inner {
    max-width: 1080px;
    margin: 0 auto;
    padding: 12px 20px 0;
    box-sizing: border-box;
  }
  .top {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px 16px;
    padding-bottom: 12px;
  }
  h1 {
    margin: 0;
    font-size: 17px;
    font-weight: 700;
  }
  h1 span {
    font-weight: 400;
    color: var(--muted);
  }
  .account {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 16px;
    font-size: 14px;
  }
  form {
    margin: 0;
  }
  .tabs {
    display: flex;
    gap: 22px;
    overflow-x: auto;
    font-size: 15px;
  }
  .tabs a {
    padding: 0 0 10px;
    color: var(--muted);
    white-space: nowrap;
  }
  .tabs a:hover {
    color: var(--text);
    text-decoration: none;
  }
  .tabs a[aria-current='page'] {
    color: var(--text);
    font-weight: 600;
    box-shadow: inset 0 -3px 0 var(--accent);
  }
  .tabs a:focus-visible {
    outline-offset: -3px;
  }
  .body {
    max-width: 800px;
    margin: 0 auto;
    padding: 18px 20px 48px;
    box-sizing: border-box;
  }
  /* The editor has the live preview beside the form. */
  .body.wide {
    max-width: 1080px;
  }
  .who {
    margin: 0 0 14px;
    font-size: 14px;
    color: var(--muted);
  }
  .who strong {
    color: var(--text);
  }
  .avatar {
    margin-right: 2px;
    font-size: 18px;
  }
  .tag {
    display: inline-block;
    margin-left: 6px;
    padding: 1px 8px;
    border: 1px solid currentColor;
    border-radius: 999px;
    color: var(--warn);
    font-size: 12px;
    font-weight: 600;
    vertical-align: 1px;
  }
  .gate {
    max-width: 440px;
  }
  .gate p {
    margin: 0 0 12px;
  }
  /* Focused by script on navigation only; it is not a control. */
  .panel:focus {
    outline: none;
  }
  @media (max-width: 480px) {
    .inner,
    .body {
      padding-left: 14px;
      padding-right: 14px;
    }
  }
</style>
