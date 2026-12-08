<!--
  The page an organizer invite link opens (docs/invites.md). The server has
  already moved the code from the URL into a cookie; this page says who sent
  the invite and walks the person through signing in and joining. It names
  no email address.
-->
<script lang="ts">
  import type { JoinView } from '../lib/types';
  import './admin/admin.css';

  let { join }: { join: JoinView } = $props();
  const invite = $derived(join.invite);
  let sending = $state(false);
</script>

<div class="admin">
  <main class="join">
    <h1>SF Beer <span>· Organizers</span></h1>
    <div class="card">
      {#if join.state === 'unavailable'}
        <p>
          {join.signInEnabled ? "Sign-in is unavailable right now. Try this link again in a minute." : "Sign-in isn't set up on this server."}
        </p>
      {:else if join.state === 'invalid' || !invite}
        <h2>This invite link doesn't work</h2>
        <p>It may have expired, been used already or been revoked. Ask the organizer who sent it for a new one.</p>
      {:else}
        <h2>{invite.inviter} invited you to organize SF Beer{invite.isAdmin ? ' as an admin' : ''}</h2>
        {#if invite.note}<p class="note">“{invite.note}”</p>{/if}

        {#if join.state === 'signin'}
          <p>
            Organizers sign in with a passkey through Beer Beer Beer Me accounts. Create an account, or sign in if you
            have one, then come back here to join.
          </p>
          <div class="actions">
            <a class="button primary" href="/auth/login?prompt=create&return_to=/join">Create an account</a>
            <a class="button" href="/auth/login?return_to=/join">Sign in</a>
          </div>
        {:else if join.state === 'already'}
          <p>You're already an organizer{join.name ? `, ${join.name}` : ''}. This invite is still unused, so it can go to someone else.</p>
          <div class="actions"><a class="button primary" href="/admin">Go to Organizers</a></div>
        {:else if join.state === 'taken'}
          <p class="error" role="alert">
            Another organizer account already uses this account's email address. Sign in with that account instead, or
            ask an admin for help.
          </p>
          <div class="actions">
            <form method="post" action="/auth/logout"><button type="submit" class="button">Sign out</button></form>
          </div>
        {:else}
          <p>Signed in as <strong>{join.name || 'your account'}</strong>. Join to start organizing events.</p>
          <form class="actions" method="post" action="/join" onsubmit={() => (sending = true)}>
            <button type="submit" class="button primary" disabled={sending}>Join as an organizer</button>
          </form>
          <p class="small">Not you? <a href="/auth/login?prompt=select_account&return_to=/join">Use another account</a></p>
        {/if}
      {/if}
    </div>
  </main>
</div>

<style>
  .join {
    max-width: 480px;
    margin: 0 auto;
    padding: 32px 20px 48px;
    box-sizing: border-box;
  }
  h1 {
    margin: 0 0 18px;
    font-size: 17px;
    font-weight: 700;
  }
  h1 span {
    font-weight: 400;
    color: var(--muted);
  }
  h2 {
    margin: 0 0 12px;
    font-size: 20px;
    line-height: 1.3;
  }
  p {
    margin: 0 0 14px;
  }
  .note {
    color: var(--muted);
    font-style: italic;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    margin: 0 0 14px;
  }
  .small {
    font-size: 14px;
    color: var(--muted);
  }
  .error {
    color: var(--danger);
  }
</style>
