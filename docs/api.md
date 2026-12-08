# REST API (`/api/v1`)

Everything the site does is an operation in one registry (`internal/apiv1`,
defined in `internal/operations`). Each operation has an `operationId`, a
method and path, input and output schemas, and who may call it. From that one
list come:

- the REST routes below;
- the OpenAPI 3.1 document at **`/api/v1/openapi.json`** (public, no key);
- the MCP tools ([mcp.md](mcp.md)): the tool name is the `operationId`.

REST and MCP decode input by the same rules, run the same code, and answer
errors in the same envelope. The admin site uses these operations too, with
its browser session.

The examples use `B=https://www.beerbeerbeer.me` (locally,
`B=http://localhost:8090`).

## Two halves

| | Public | Admin |
|---|---|---|
| Paths | `/api/v1/…` | `/api/v1/admin/…` |
| Auth | none | an API key, or the admin site's browser session |
| Methods | `GET` only | `GET`, `POST`, `PATCH`, `DELETE` |
| CORS | `Access-Control-Allow-Origin: *` | none (call it from a script or agent, not another site) |
| Caching | `Cache-Control: public, max-age=60`, `ETag`, `304` | `no-store` |
| Rate limit | 120 requests a minute per IP, shared with `/mcp` | 300 a minute per key (or session), shared with `/admin/mcp` |

The public half never shows a draft, an organizer, an email address or
anything else that is not already on the public site. A draft's id answers
`404`. Public results are cached for 60 seconds, and any admin change clears
the cache, so a publish shows up at once.

## Authentication (admin)

Send an API key in the `Authorization` header, nowhere else:

```sh
export BEERME_API_KEY='bm_…'        # from /admin/keys; shown once
curl -H "Authorization: Bearer $BEERME_API_KEY" $B/api/v1/admin/me
```

A key is never read from a cookie or a query string, so it cannot leak through
URLs or logs. A write made with a key needs no same-origin check, since no
browser sends the key on its own.

The admin site calls the same routes with its sign-in cookie
(`accounts_rp_session`, from accounts.beerbeerbeer.me). A state-changing call
with the cookie must come from the site's own pages (`Origin` or
`Sec-Fetch-Site` is checked); anything else is `403`.

### API keys

Organizers make, list and revoke **their own** keys at **`/admin/keys`**.

- **Format:** `bm_` and 43 characters (32 random bytes, base64url). The first
  12 characters are kept in the clear as the key's prefix, shown in the list.
- **Storage:** only the SHA-256 of the key. A presented key is looked up by its
  prefix and its hash compared in constant time. A database dump holds no
  usable key.
- **Shown once:** the secret is in the create response and on screen until you
  press *Done*. It is never logged or stored in the browser.
- **Expiry:** 30, 90 (the default) or 365 days, fixed at creation.
- **Revocation** applies to the next request. A revoked or expired key, an
  unknown one, and one whose organizer was removed all answer the same `401`.
- **Last used** is recorded at most once a minute per key.
- **Keys cannot manage keys.** `list_api_keys`, `create_api_key` and
  `revoke_api_key` need the browser session; a key gets `403`. A leaked key
  cannot mint more of itself.
- **Audit:** every change records the organizer, the key's name and the route
  (`session`, `api_key`, `mcp` or `upload`).

### Scopes

| Scope | Allows |
|---|---|
| `events:read` | read events, drafts included, and location settings |
| `events:write` | create, edit, publish, unpublish, cancel, reinstate, duplicate and delete drafts (includes `events:read`) |
| `venues:read` | read venues |
| `venues:write` | add and edit venues (includes `venues:read`) |
| `images:read` | list images |
| `images:write` | upload images (includes `images:read`) |
| `social:read` | read an event's social posts and a location's social status; never credentials |
| `social:write` | edit, send now and skip social posts; pause posting (includes `social:read`). Resuming also needs an admin organizer |
| `audit:read` | read the audit log |
| `organizers:admin` | list organizers and invites, and remove organizers. Only an admin organizer can hold it, and it stops working if they stop being an admin |

Presets: **read-only** (every `:read` scope) and **all** (every scope the
organizer may hold). The browser session can do everything its organizer can.

## Lists

Lists take `limit` (1 to 200, default 20) and `cursor`, and return:

```json
{"items": [ … ], "nextCursor": "eyJ0Ijoi…"}
```

Pass `nextCursor` back as `cursor` until it is `null`. Event lists return
compact rows (`id`, `title`, `status`, date and time, `venueName`) unless
`detail=true`.

## Times

Every date and time is in the location's time zone (`America/Los_Angeles` for
`sf`). Input dates are `YYYY-MM-DD`, times `HH:MM` (24-hour). An end at or
before the start runs past midnight; an event lasts at most 12 hours. Output
instants are RFC 3339 with the offset.

## Errors

Every error is one envelope:

```json
{"error": {"code": "validation", "message": "Give a date as YYYY-MM-DD, such as 2026-12-08.", "fields": {"date": "Give a date as YYYY-MM-DD, such as 2026-12-08."}}}
```

| Status | `code` | Meaning |
|---|---|---|
| 400 | `validation` | `fields` names each field at fault. Unknown fields and query parameters are refused, and the message lists the ones the operation takes |
| 401 | `unauthorized` | no valid key or session (`WWW-Authenticate: Bearer`) |
| 403 | `forbidden` | the key lacks the scope, the operation is admin-only or session-only, or a session write was cross-site |
| 404 | `not_found` | the message names the list operation that gives the ids |
| 405 | `method_not_allowed` | `Allow` lists the methods the path takes |
| 409 | `conflict` | the data's state refuses it, e.g. publishing a published event |
| 413 | `too_large` | a JSON body over 64 KB, or an image over 15 MB |
| 415 | `validation` | the body is not `application/json` (or, for an upload, not `multipart/form-data`) |
| 429 | `rate_limited` | wait `Retry-After` seconds. Ten failed key checks a minute from one IP also get it |
| 500 | `internal` | logged on the server; the cause is never sent |

Branch on `code`, not on `message`.

## Operations

Public, no key:

| Operation | Method and path |
|---|---|
| `list_locations` | `GET /api/v1/locations` |
| `get_location` | `GET /api/v1/locations/{slug}`: description, time zone, feed URLs (`ical`, `webcal`, `rss`, `atom`, `eventsJson`, `fragment`), images, social links, the next event |
| `list_events` | `GET /api/v1/locations/{slug}/events?when=upcoming\|past\|all&detail=&limit=&cursor=` |
| `get_event` | `GET /api/v1/events/{id}`: in full, with its `.ics`, Luma link and images |
| `next_event` | `GET /api/v1/locations/{slug}/next-event`: `{"event": null}` when none is scheduled |
| `list_venues` | `GET /api/v1/locations/{slug}/venues`: bars that hosted a public event |
| `guide` | `GET /api/v1/guide?topic=`: the docs MCP clients read on demand |

Admin:

| Operation | Method and path | Scope |
|---|---|---|
| `whoami` | `GET /api/v1/admin/me` | any key |
| `get_location_settings` | `GET /api/v1/admin/locations/{slug}` | `events:read` |
| `list_events_admin` | `GET /api/v1/admin/locations/{slug}/events?status=&when=&detail=&limit=&cursor=` | `events:read` |
| `get_event_admin` | `GET /api/v1/admin/events/{id}` | `events:read` |
| `create_event` | `POST /api/v1/admin/locations/{slug}/events` | `events:write` |
| `update_event` | `PATCH /api/v1/admin/events/{id}`: fields left out keep their values | `events:write` |
| `publish_event`, `unpublish_event`, `cancel_event`, `reinstate_event`, `duplicate_event` | `POST /api/v1/admin/events/{id}/publish` (and so on) | `events:write` |
| `delete_draft` | `DELETE /api/v1/admin/events/{id}` | `events:write` |
| `list_venues_admin` | `GET /api/v1/admin/locations/{slug}/venues` | `venues:read` |
| `create_venue` | `POST /api/v1/admin/locations/{slug}/venues` | `venues:write` |
| `update_venue` | `PATCH /api/v1/admin/venues/{id}` | `venues:write` |
| `list_images` | `GET /api/v1/admin/locations/{slug}/images` | `images:read` |
| `upload_image` | `POST /api/v1/admin/locations/{slug}/images`, multipart | `images:write` |
| `create_image_upload` | `POST /api/v1/admin/locations/{slug}/image-uploads` | `images:write` |
| `list_organizers` | `GET /api/v1/admin/organizers` | `organizers:admin` |
| `list_invites` | `GET /api/v1/admin/invites` | `organizers:admin` |
| `create_invite`, `revoke_invite` | `POST /api/v1/admin/invites`, `DELETE /api/v1/admin/invites/{id}` | browser session only, admins |
| `remove_organizer` | `DELETE /api/v1/admin/organizers/{id}` | `organizers:admin` |
| `list_social_posts` | `GET /api/v1/admin/events/{id}/social-posts` | `social:read` |
| `get_social_post` | `GET /api/v1/admin/social-posts/{id}` | `social:read` |
| `update_social_post` | `PATCH /api/v1/admin/social-posts/{id}`: `body`, `scheduledAt` | `social:write` |
| `send_social_post`, `skip_social_post` | `POST /api/v1/admin/social-posts/{id}/send` (`/skip`) | `social:write` |
| `get_social_status` | `GET /api/v1/admin/locations/{slug}/social`: accounts (no credentials), templates, paused, dry run | `social:read` |
| `set_social_paused` | `POST /api/v1/admin/social/paused` `{"paused": true}` | `social:write` (resume: admins) |
| `list_audit_log` | `GET /api/v1/admin/audit?detail=&limit=&cursor=` | `audit:read` |
| `list_api_keys`, `create_api_key`, `revoke_api_key` | `GET`/`POST /api/v1/admin/keys`, `DELETE /api/v1/admin/keys/{id}` | browser session only |
| `save_social_connection`, `test_social_connection`, `delete_social_connection` | `POST /api/v1/admin/locations/{slug}/social/{network}` (`/test`), `DELETE` the same | browser session only, admins |
| `update_social_settings` | `PATCH /api/v1/admin/locations/{slug}/social`: templates, hashtags, grace period, reminder time | browser session only, admins |

Not an operation: `POST /api/v1/admin/uploads/{id}`, the upload ticket's
target (below). The OpenAPI document lists it too.

The OpenAPI document has each operation's schemas, `x-required-scope`, and
`x-mcp` (`public`, `admin`, `both` or `none`, with `x-mcp-excluded` saying
why).

## Rules worth knowing

- **Drafts are private.** `create_event` and `duplicate_event` make drafts.
  `publish_event` puts an event on `/{slug}/`, the iCal, RSS and Atom feeds,
  `events.json` and the fragment at once.
- **Every change bumps the event's iCal `SEQUENCE`**, so subscribed calendars
  replace their copy. Editing a venue bumps all its events.
- **Cancel, don't delete.** `cancel_event` keeps a published event in the
  feeds as cancelled, so calendars hear about it; `reinstate_event` undoes it.
  Only a draft can be deleted.
- **Duplicate** makes next month's draft on the same weekday of the same week
  (the second Tuesday stays the second Tuesday), at the same local time, with
  no Luma link. A fifth weekday the next month lacks becomes its last.
- **Titles:** a blank title takes the venue's name, and a title that was just
  the venue's name follows the event to a new venue.
- **Images:** JPEG, PNG, GIF or WebP, at most 15 MB, alt text required. Each
  is served at three sizes, re-encoded with location and other metadata
  stripped. The server never fetches an image from a URL.
- **Social posts** ([social-posts.md](social-posts.md)): publishing writes
  the posts; `send_social_post` posts publicly within seconds. A post is
  never sent twice, and an edit after it went marks it `stale` rather than
  reposting. Credentials are saved only from an admin's browser session and
  never come back from any operation.
- **Organizers** ([invites.md](invites.md)): an admin invites someone with
  a single-use link made in `/admin/organizers`; making and revoking links
  is browser-session only, never an API key. Organizers are named, never
  given by email address. Removing someone disables them, which signs them
  out of `/admin` and stops their keys; an invite link brings them back.
  Nobody can remove themselves or the last admin.

## Examples

```sh
# Public
curl $B/api/v1/locations/sf/next-event
curl "$B/api/v1/locations/sf/events?when=past&limit=5"
curl $B/api/v1/openapi.json

# Admin
H="Authorization: Bearer $BEERME_API_KEY"
curl -H "$H" "$B/api/v1/admin/locations/sf/events?status=draft"
curl -H "$H" "$B/api/v1/admin/locations/sf/venues?limit=200"

# A draft at an existing venue; start and end default to the location's (18:00-20:00)
curl -H "$H" -H 'Content-Type: application/json' \
     -d '{"date":"2026-12-08","venueId":"6cd6822f-…"}' \
     $B/api/v1/admin/locations/sf/events

# …or at a new one
curl -H "$H" -H 'Content-Type: application/json' \
     -d '{"date":"2026-12-08","newVenue":{"name":"Zam Zam","address":"1633 Haight St"}}' \
     $B/api/v1/admin/locations/sf/events

# Change one field, then publish
curl -X PATCH -H "$H" -H 'Content-Type: application/json' -d '{"lumaUrl":"https://luma.com/sfbeer-dec"}' $B/api/v1/admin/events/$ID
curl -X POST -H "$H" $B/api/v1/admin/events/$ID/publish

# Next month's draft
curl -X POST -H "$H" $B/api/v1/admin/events/$ID/duplicate

# Upload an image, then use it as the banner
curl -H "$H" -F file=@banner.jpg -F 'alt=The bar at Zam Zam' $B/api/v1/admin/locations/sf/images
curl -X PATCH -H "$H" -H 'Content-Type: application/json' -d '{"bannerId":"…"}' $B/api/v1/admin/events/$ID

# The audit log
curl -H "$H" "$B/api/v1/admin/audit?limit=10"
```

### Upload tickets

`create_image_upload {"alt": "…"}` (REST or MCP) returns a single-use ticket,
valid for 10 minutes, as a ready-to-run command:

```sh
curl -sS -H 'Authorization: Bearer bmu_…' -F file=@IMAGE $B/api/v1/admin/uploads/<ticket id>
```

The URL holds only the ticket id; the secret goes in the header. The upload
goes through the same checks as `upload_image` and is recorded as the
organizer and key that made the ticket (route `upload`). A failed upload leaves
the ticket usable; a successful one uses it up.

## Code

| Path | Role |
|---|---|
| `internal/apiv1` | the registry, REST router, binding, OpenAPI, rate limits, cache, logging |
| `internal/operations` | every operation, the guide text, the upload-ticket route; the tests |
| `internal/admin` | the organizer rules (events, venues, images, organizers, audit log) |
| `internal/apikeys` | keys, scopes, upload tickets |
| `internal/apierr` | the error envelope |
| `internal/mcpserver` | the two MCP servers |
| `migrations/0003_api_keys.sql` | `api_keys`, `upload_tickets`, audit columns |
