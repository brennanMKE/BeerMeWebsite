<script lang="ts">
  import { tick } from 'svelte';
  import type { Me } from '../lib/types';
  import './admin/admin.css';
  import ConfirmDialog from './admin/ConfirmDialog.svelte';
  import EventEditor from './admin/EventEditor.svelte';
  import EventList from './admin/EventList.svelte';
  import Notice from './admin/Notice.svelte';
  import ApiKeys from './admin/ApiKeys.svelte';
  import Settings from './admin/Settings.svelte';
  import { link, route } from './admin/router.svelte';

  let { me }: { me: Me } = $props();
  const who = $derived(me.name || me.email || 'you');
  // One location today; the editor is written per location for later ones.
  const slug = 'sf';
  const page = $derived.by(() => {
    const m = /^\/admin\/events\/([^/]+)\/?$/.exec(route.path);
    if (m) return { kind: 'event' as const, id: m[1] === 'new' ? null : m[1] };
    if (/^\/admin\/keys\/?$/.test(route.path)) return { kind: 'keys' as const, id: null };
    if (/^\/admin\/settings\/?$/.test(route.path)) return { kind: 'settings' as const, id: null };
    return { kind: 'list' as const, id: null };
  });
  const labels = { event: 'Event', list: 'Events', keys: 'API keys', settings: 'Settings' };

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

<main class="admin" class:wide={page.kind === 'event'}>
  <p class="crumb"><a href="/sf/">← SF Beer</a></p>
  <h1>Organizers</h1>

  {#if !me.signInEnabled}
    <p>Sign-in isn't set up on this server.</p>
  {:else if !me.signInReady}
    <p>Sign-in is unavailable right now. Try again in a minute.</p>
  {:else if !me.signedIn}
    <p>Organizers sign in with a passkey through Beer Beer Beer Me accounts.</p>
    <a class="button primary" href="/auth/login?return_to=/admin">Sign in</a>
  {:else if me.organizer}
    <p class="who">
      {#if me.avatar}<span class="avatar" aria-hidden="true">{me.avatar}</span>{/if}
      Signed in as <strong>{who}</strong>
      {#if me.organizer.isAdmin}<span class="tag">Admin</span>{/if}
    </p>
    <nav class="tabs" aria-label="Organizers">
      <a href="/admin/events" onclick={link} aria-current={page.kind === 'list' || page.kind === 'event' ? 'page' : undefined}>Events</a>
      <a href="/admin/keys" onclick={link} aria-current={page.kind === 'keys' ? 'page' : undefined}>API keys</a>
      {#if me.organizer.isAdmin}
        <a href="/admin/settings" onclick={link} aria-current={page.kind === 'settings' ? 'page' : undefined}>Settings</a>
      {/if}
    </nav>
    <section class="panel" tabindex="-1" aria-label={labels[page.kind]} bind:this={panel}>
      {#key page.kind + (page.id ?? '')}
        {#if page.kind === 'event'}
          <EventEditor {slug} id={page.id} />
        {:else if page.kind === 'settings'}
          <Settings {slug} isAdmin={me.organizer.isAdmin} />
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
    <p class="who">Signed in as <strong>{who}</strong>.</p>
    <p>This account isn't an organizer for SF Beer. Ask an organizer to invite you, then sign in again.</p>
  {/if}

  {#if me.signedIn}
    <div class="row">
      <form method="post" action="/auth/logout"><button type="submit" class="button">Sign out</button></form>
      {#if me.accountsUrl}<a class="button" href={me.accountsUrl}>Your account</a>{/if}
    </div>
  {/if}
</main>

<style>
  .admin {
    max-width: 680px;
    margin: 40px auto;
    padding: 20px 24px 28px;
    background: var(--surface);
    box-shadow: var(--shadow-card);
    border-radius: 10px;
    text-align: left;
    box-sizing: border-box;
  }
  /* The editor has the live preview beside the form. */
  .admin.wide {
    max-width: 1040px;
  }
  h1 {
    margin: 0 0 16px;
  }
  .who {
    font-size: 18px;
    margin-bottom: 4px;
  }
  .avatar {
    font-size: 22px;
    margin-right: 4px;
  }
  .tag {
    display: inline-block;
    margin-left: 6px;
    padding: 2px 8px;
    border-radius: 999px;
    background: var(--highlight);
    color: var(--warn);
    font-size: 12px;
    font-weight: bold;
    vertical-align: middle;
  }
  .tabs {
    display: flex;
    gap: 18px;
    margin-top: 14px;
    font-size: 15px;
  }
  .tabs a {
    padding-bottom: 2px;
  }
  .tabs a[aria-current='page'] {
    color: inherit;
    font-weight: bold;
    border-bottom: 2px solid var(--accent);
  }
  .panel {
    margin: 8px 0 8px;
    padding-top: 16px;
    border-top: 1px solid var(--border);
  }
  /* Focused by script on navigation only; it is not a control. */
  .panel:focus {
    outline: none;
  }
  .row {
    display: flex;
    gap: 10px;
    margin-top: 20px;
  }
  form {
    margin: 0;
  }
  @media (max-width: 480px) {
    .admin {
      margin: 0 auto;
      padding: 16px 14px 24px;
      border-radius: 0;
    }
  }
</style>
