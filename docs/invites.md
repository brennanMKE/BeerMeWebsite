# Organizer invites

New organizers join with a link an admin makes. The design follows Agora's
sign-up invites, with one change: an invite is bound to the **account that
uses it** (its Portiko subject), never to an email address. BeerMe pages
don't show or send anyone's address.

## Making one

An admin opens **Organizers** in `/admin` (`/admin/organizers`) and makes an
invite:

| Field | |
|---|---|
| Who it's for | optional note, up to 200 characters, shown on the join page. An email address is refused. |
| Make them an admin | the organizer it makes can invite and remove organizers |
| Link works for | 1, 3, 7 (default), 14 or 30 days |

The link, `https://www.beerbeerbeer.me/join/<code>`, is shown **once**, with a
copy button. Only a SHA-256 hash of the code is stored. Every invite works
**once**. The admin sends it however they like; the site sends nothing.

The same screen lists organizers (name, admin, last sign-in), open invites,
and past ones (used by whom, revoked, expired), with revoke and remove.

## Using one

1. `GET /join/<code>` puts the code in a cookie (`__Host-beerme-join`:
   HttpOnly, SameSite=Lax, one hour) and redirects to `/join`, so the code
   leaves the address bar, history, logs and referrers.
2. `/join` says who sent the invite and the note. Signed out, it offers
   **Create an account** (`/auth/login?prompt=create&return_to=/join`) and
   **Sign in** (`return_to=/join`) at accounts.beerbeerbeer.me.
3. Back at `/join`, signed in, **Join as an organizer** posts to `/join`
   (same origin only), which redeems the invite for that account and lands
   in `/admin`.

## The rules

- **One conditional update.** Redeeming creates (or updates) the organizer
  and spends the invite with `UPDATE … WHERE` it is still unused, unrevoked
  and unexpired, in one transaction. If nothing is updated, the whole thing
  rolls back: of several people racing for one link, exactly one gets in.
- **A live invite** is not used, revoked or expired, and its maker is still
  an active admin. Removing an admin, or making them not an admin, stops
  their open invites.
- **Already an organizer:** the invite is not spent, and the page says so.
  An admin invite opened by an organizer who isn't an admin makes them one,
  and is spent.
- **A removed organizer** who uses an invite is enabled again.
- **Same address, other account:** organizers' addresses are unique, so an
  account whose verified address already belongs to another organizer is
  refused; the page suggests signing in with that account.
- **Only a person makes or revokes invites**: `create_invite` and
  `revoke_invite` take the browser session, never an API key or MCP.
  `list_invites` works with `organizers:admin`.
- **Audit log:** `invite.created`, `invite.revoked`, `organizer.joined`,
  `organizer.enabled` and `organizer.made_admin`.
- **Before invite links,** organizers were invited by email address. Those
  invitations, if any are still waiting, are claimed at sign-in as before,
  but no new ones can be made.

## Code

| | |
|---|---|
| `migrations/0006_organizer_invites.sql` | the table; reserves the `join` slug |
| `internal/auth/invites.go` | codes, the live-invite rule, lookup, redemption, the join page's view |
| `internal/admin/invites.go` | make, list, revoke |
| `internal/web/join.go` | `/join/<code>`, `/join` |
| `web/src/views/Join.svelte`, `web/src/views/admin/Organizers.svelte` | the pages |
