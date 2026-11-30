<script lang="ts">
  import type { Me } from '../lib/types';
  import EventEditor from './admin/EventEditor.svelte';
  import EventList from './admin/EventList.svelte';
  import { route } from './admin/router.svelte';

  let { me }: { me: Me } = $props();
  const who = $derived(me.name || me.email || 'you');
  // One chapter today; the editor is written per chapter for later ones.
  const slug = 'sf';
  const page = $derived.by(() => {
    const m = /^\/admin\/events\/([^/]+)\/?$/.exec(route.path);
    if (m) return { kind: 'event' as const, id: m[1] === 'new' ? null : m[1] };
    return { kind: 'list' as const, id: null };
  });
</script>

<main class="admin">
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
      {#if me.organizer.isAdmin}<span class="badge">Admin</span>{/if}
    </p>
    <section class="panel">
      {#key page.kind + (page.id ?? '')}
        {#if page.kind === 'event'}
          <EventEditor {slug} id={page.id} />
        {:else}
          <EventList {slug} />
        {/if}
      {/key}
    </section>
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
    background: white;
    box-shadow: 0 0 10px rgba(0, 0, 0, 0.1);
    border-radius: 10px;
    text-align: left;
    box-sizing: border-box;
  }
  .crumb {
    margin: 0 0 8px;
    font-size: 14px;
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
  .badge {
    display: inline-block;
    margin-left: 6px;
    padding: 2px 8px;
    border-radius: 999px;
    background: #fff3d6;
    color: #8a5a00;
    font-size: 12px;
    font-weight: bold;
    vertical-align: middle;
  }
  .panel {
    margin: 18px 0 8px;
    padding-top: 16px;
    border-top: 1px solid #eee;
  }
  .row {
    display: flex;
    gap: 10px;
    margin-top: 20px;
  }
  form {
    margin: 0;
  }
  .button {
    display: inline-block;
    padding: 8px 14px;
    border: 1px solid #007bff;
    border-radius: 6px;
    background: white;
    color: #007bff;
    font: inherit;
    font-size: 14px;
    cursor: pointer;
  }
  .button:hover {
    text-decoration: none;
    background: #eef5ff;
  }
  .button.primary {
    background: #007bff;
    color: white;
  }
</style>
