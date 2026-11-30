# Social posts: Bluesky and Mastodon

Each location can post its events to one Bluesky account and one Mastodon
account (PRD §5.4). Publishing an event writes the posts; a worker in the
server sends them at their times. This page covers connecting the accounts,
what gets posted when, and the switches that stop it.

## Connect the accounts

Settings (`/admin/settings`) is for admin organizers. Credentials are saved
per location, sealed with `ENCRYPTION_KEY` ([configuration.md](configuration.md)),
and are write-only: no screen, API call, log line or audit entry shows them
again. Leaving the secret field blank when saving keeps the saved one. If the
server has no `ENCRYPTION_KEY`, Settings says connections are off and the rest
of the site works as usual.

**Save and test** saves the account and signs in with it at once; the result
("Connected as @sf.beerbeerbeer.me", or what went wrong) shows beside the
form. **Test connection** signs in again. **Disconnect** deletes the saved
credentials and cancels posts waiting to go to that account; posts already
sent stay up.

### Bluesky: an app password

Use an app password, never the account password. An app password can post
but cannot change the account's password or delete it, and can be revoked on
its own.

1. Sign in to Bluesky as the location's account (SF: `sf.beerbeerbeer.me`).
2. Settings → Privacy and security → App passwords → Add App Password.
   Name it after the site ("beerbeerbeer.me"). Leave "Allow access to your
   direct messages" off.
3. Copy the password (`xxxx-xxxx-xxxx-xxxx`). Bluesky shows it once.
4. In `/admin/settings`, Bluesky: the handle (default `sf.beerbeerbeer.me`),
   paste the app password, **Save and test**.

Advanced → PDS is only for an account hosted somewhere other than
`bsky.social`. To rotate: add a new app password, save it here, then delete
the old one in Bluesky.

### Mastodon: an access token

The instance is not chosen yet (PRD Q1); any `https` instance works.

1. Sign in on the instance as the location's account.
2. Preferences → Development → New application. Name: "beerbeerbeer.me";
   website: `https://www.beerbeerbeer.me`. Scopes: untick everything, then
   tick only **`write:statuses`** and **`write:media`**. (Some older instances
   also want `read:accounts` for the connection test.)
3. Submit, open the application, and copy **Your access token**.
4. In `/admin/settings`, Mastodon: the instance URL (`https://mastodon.social`),
   paste the token, **Save and test**.

To rotate, regenerate the token on the instance and save the new one here.

## What gets posted, and when

Every post is a row in `social_posts`, one per network, with a state:
`draft`, `scheduled`, `sending`, `sent`, `failed` or `cancelled`.

| When | What happens |
|---|---|
| **Publish** | For each connected account: an **announcement**, scheduled after the location's grace period (default 2 minutes), and a **reminder** at the reminder time (default 10:00, location time) on the event's day. A past event gets nothing; a reminder that would fall before the announcement or after the start is left out. |
| **Unpublish** | Every post not yet sent is cancelled. Within the grace period, that means nothing was posted. Publishing again writes fresh posts, except an announcement that already went. |
| **Cancel** a published event | Posts not yet sent are dropped. Where the announcement **had** gone out, a **cancellation** post is written for that account, after the same grace period. Before any announcement, cancelling just drops the pending posts. |
| **Reinstate** | A cancellation post that has not gone is dropped; the announcement and reminder come back where they had not gone. |
| **Edit** the event or its venue | Posts not yet sent and not edited by hand are rewritten from the template (a reminder moves with the date). A post that was already sent, or whose text an organizer changed, is marked **stale** and is never reposted: post a correction by hand if it matters. A change no post shows (notes, the Luma link) changes nothing. |

With **Review first** on (Settings → Posts), new posts wait as drafts: they
go only when someone presses **Send now** or gives them a time.

### In the event editor

The **Social posts** section lists each account's posts with their state and
time. Until a post goes, its text can be changed, with the limit counted as
the network counts it: **Bluesky 300 graphemes** (an emoji or a flag is one),
**Mastodon 500 characters** (every link counts as 23). **Send now** posts
within seconds; **Skip** drops it. Both ask first. Once sent, the post links
to itself on the network ("View on Bluesky").

The same is on the API and the admin MCP server: `list_social_posts`,
`get_social_post`, `update_social_post`, `send_social_post` (PUBLIC),
`skip_social_post`, `get_social_status` and `set_social_paused`, with the
`social:read` and `social:write` scopes ([api.md](api.md), [mcp.md](mcp.md)).
Connections and templates are changed only from an admin's browser session.

## What a post says

The text comes from the location's template for its kind (Settings → Posts),
with these placeholders:

| Placeholder | Becomes |
|---|---|
| `{title}` | the event's title |
| `{venue}` | the bar's name |
| `{date}` | `Tuesday, December 8` |
| `{time}` | `6PM–8PM` |
| `{address}` | the bar's address |
| `{url}` | the event on the site: `https://www.beerbeerbeer.me/sf/#event-…` (short links come later) |
| `{hashtags}` | the location's hashtags, `#sanfrancisco #swiftlang` |

The defaults:

```
SF Beer this month: {venue}, {date}, {time}.
{address}

{url}

{hashtags}
```

and `Tonight: SF Beer at {venue}, {time}.` for the reminder, and
`Cancelled: SF Beer at {venue} on {date} is off. Sorry!` for a cancellation.

**Hashtags** go on the last line, lowercase, at most two. On Mastodon they
are how people who don't follow the account find a post; on Bluesky they are
clickable and searchable. The defaults are `#sanfrancisco #swiftlang`.

**The picture**: the event's photo, else its banner (each falls back to the
venue's photo), at 1200 px, with its alt text. On Mastodon it is attached as
media with the alt text as its description; the instance makes the link
card from the page. On Bluesky a post has one embed, so the picture is
attached as an image with its alt text, and the link stays a clickable link
in the text; with no picture, the post carries a link card instead.

## Sending, retries and never twice

The worker runs in the `beerme` server. Every 15 seconds (and at once after
Send now) it claims a due post by moving it from `scheduled` to `sending` in
one statement, so no two workers ever have the same row, then posts it:

- **Bluesky**: signs in with the app password (`createSession`, then
  `refreshSession` as needed), uploads the picture (`uploadBlob`) and creates
  the post (`createRecord`) with link and hashtag facets. The record key is
  fixed per row, so a retry first finds the post an earlier attempt made.
- **Mastodon**: `POST /api/v2/media` with the alt text, then
  `POST /api/v1/statuses` with the row's `Idempotency-Key`, so a retry returns
  the status the first attempt made.

It records the remote id (Bluesky `at://` URI, Mastodon status id) and the
post's URL. A failure the network says is temporary (a 5xx, a rate limit, a
timeout) is retried after 1, 5 and 15 minutes; after 4 attempts, or at once
for a refusal such as a revoked app password, the post is **failed** with the
reason (never a credential). Send now on a failed post tries again from the
start. A post is never sent twice: only a `scheduled` row is claimed, and a
`sent` one is never changed back.

If the server stops while a post is `sending`, it is retried on the next
start: safe on Bluesky (the fixed record key) and on Mastodon within the hour
an instance remembers an Idempotency-Key. A Mastodon post interrupted longer
ago than that is marked failed with a note to check the account before
sending it again.

## Stopping it

- **Pause all posting** (Settings → Posting, or `set_social_paused`): nothing
  is sent for any location until resumed. Any organizer with `social:write` may
  pause; resuming needs an admin. Posts that came due meanwhile go when
  resumed; skip any that are no longer right first.
- **`SOCIAL_PAUSED=1`** on the server pauses the same way, and Settings cannot
  resume over it.
- **`SOCIAL_DRY_RUN=1`**: the worker logs each post it would send and records
  it as sent with **dry run** on it, calling no network. Staging
  (next.beerbeerbeer.me) runs with it. A dry-run announcement counts as sent,
  so cancelling afterwards writes the cancellation post, as in production.

## Code

| Path | Role |
|---|---|
| `internal/social` | sealing, settings and templates, the post lifecycle (`lifecycle.go`), the worker (`worker.go`) |
| `internal/bluesky`, `internal/mastodon` | the network clients, adapted from Open Circuit SF |
| `internal/operations/social.go` | the API and MCP operations |
| `web/src/views/admin/Settings.svelte`, `SocialPosts.svelte` | the screens |
| `migrations/0004_social.sql` | `social_connections`, `social_settings`, `social_posts` |

The tests never call a real network: the clients and the worker run against
`httptest` fakes.
