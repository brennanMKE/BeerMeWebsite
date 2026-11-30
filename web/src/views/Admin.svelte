<script lang="ts">
  import type { Me } from '../lib/types';

  let { me }: { me: Me } = $props();
  const who = $derived(me.name || me.email || 'you');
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
    <p class="muted">{me.organizer.email}</p>
    <section class="card">
      <h2>Events</h2>
      <p>The event editor is next: create, duplicate, publish and cancel events, and manage venues and images.</p>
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
    max-width: 600px;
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
  .muted {
    color: #666;
    margin-top: 0;
  }
  .card {
    margin: 20px 0;
    padding: 14px 16px;
    border: 1px solid #e5e5e5;
    border-radius: 8px;
    background: #fafafa;
  }
  .card h2 {
    margin: 0 0 6px;
    font-size: 17px;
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
