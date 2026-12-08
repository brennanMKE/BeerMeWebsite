# MCP servers: public (`/mcp`) and admin (`/admin/mcp`)

The site runs two MCP servers, both Streamable HTTP, stateless, answering in
JSON. Every tool is an operation of the [`/api/v1`](api.md) registry: the tool
name is its `operationId`, and a call runs the same validation and code as the
REST route, with the same error envelope.

| | `https://www.beerbeerbeer.me/mcp` | `https://www.beerbeerbeer.me/admin/mcp` |
|---|---|---|
| For | anyone's agent | organizers' agents |
| Key | none | an API key, `Authorization: Bearer bm_…` |
| Tools | 7, read-only | up to 29, filtered by the key's scopes |
| Rate limit | 120 a minute per IP, shared with the public REST API | 300 a minute per key, shared with `/api/v1/admin/` |

## Public server

```sh
claude mcp add --transport http beerme https://www.beerbeerbeer.me/mcp
```

No key, so this one is safe to share in a project's `.mcp.json`.

| Tool | Does |
|---|---|
| `list_locations` | the cities (just `sf` today) |
| `get_location` | description, time zone, feed URLs, social links, the next event |
| `list_events` | upcoming, past or all; compact rows unless `detail: true`; paged |
| `get_event` | one event in full: venue, address, map and Yelp links, `.ics`, Luma, images |
| `next_event` | the next event still on, in full, or `null` |
| `list_venues` | the bars it has met at |
| `guide` | docs on demand (below) |

Drafts never appear.

## Admin server

### 1. Make a key

Sign in at **`/admin/keys`** and make a key:

- **What it may do.** *Read only* for an agent that only looks; *Everything*
  for one that runs the month; or choose scopes ([api.md → Scopes](api.md#scopes)).
- **One key per client**, named for where it runs ("Claude Code on my laptop"),
  so the audit log says which one acted.
- **Expiry.** Keep the 90-day default and make a new one before it runs out.

The key is shown once. Copy it straight into your shell.

### 2. Connect Claude Code

```sh
export BEERME_API_KEY='bm_…'
claude mcp add --transport http beerme-admin https://www.beerbeerbeer.me/admin/mcp \
  --header "Authorization: Bearer $BEERME_API_KEY"
```

Your shell expands `$BEERME_API_KEY` when you run this, so the key is saved in
your own Claude Code config (`~/.claude.json`, local scope by default).
**Never add it with `--scope project`**, which writes the key into `.mcp.json`
in the repository, where it gets committed. To share the server definition
without the key, check in a `.mcp.json` that uses Claude Code's
environment-variable expansion instead, and keep the key in your environment:

```json
{
  "mcpServers": {
    "beerme-admin": {
      "type": "http",
      "url": "https://www.beerbeerbeer.me/admin/mcp",
      "headers": { "Authorization": "Bearer ${BEERME_API_KEY}" }
    }
  }
}
```

Check with `claude mcp list`, or `/mcp` inside a session, then ask it to
"call whoami": it answers with the key's organizer, name, scopes and expiry.

For a local server, use `http://localhost:8090/admin/mcp` with a key made on
your local `/admin/keys`.

### 3. Rotate and revoke

- **Rotate:** make the new key first, then `claude mcp remove beerme-admin` and
  add it again with the new key. Call `whoami` to check. Then revoke the old
  key at `/admin/keys`.
- **Revoke** at once if a key may have leaked. It stops working on the next
  request; a client shows the `401` as a failed connection.
- A key also stops working when it expires, or when its organizer is removed.

### 4. Tools

The tool list is the operations the key's scopes allow. A key never sees, and
cannot call, a tool outside its scopes.

| Tool | Scope | Note |
|---|---|---|
| `whoami` | any key | |
| `guide` | any key | the same as the public one |
| `get_location_settings` | `events:read` | time zone, default times |
| `list_events_admin` | `events:read` | drafts included; filters `status`, `when` |
| `get_event_admin` | `events:read` | |
| `create_event` | `events:write` | a draft; private until published |
| `update_event` | `events:write` | only the fields you send change |
| `publish_event` | `events:write` | **PUBLIC** |
| `unpublish_event` | `events:write` | **PUBLIC** |
| `cancel_event` | `events:write` | **PUBLIC** |
| `reinstate_event` | `events:write` | **PUBLIC** |
| `duplicate_event` | `events:write` | next month's draft |
| `delete_draft` | `events:write` | **DESTRUCTIVE** |
| `list_venues_admin` | `venues:read` | |
| `create_venue`, `update_venue` | `venues:write` | |
| `list_images` | `images:read` | |
| `create_image_upload` | `images:write` | see Images |
| `list_organizers`, `list_invites` | `organizers:admin` | admin organizers only; invite links are made in `/admin`, not over MCP |
| `remove_organizer` | `organizers:admin` | **DESTRUCTIVE** |
| `list_social_posts`, `get_social_post` | `social:read` | an event's Bluesky and Mastodon posts ([social-posts.md](social-posts.md)) |
| `get_social_status` | `social:read` | connected accounts (never credentials), templates, paused, dry run |
| `update_social_post` | `social:write` | an unsent post's text or time |
| `send_social_post` | `social:write` | **PUBLIC**: posts within seconds |
| `skip_social_post` | `social:write` | |
| `set_social_paused` | `social:write` | pause all posting; resuming needs an admin organizer |
| `list_audit_log` | `audit:read` | |

Not tools: `upload_image` (a multipart file upload; see Images);
`list_api_keys`, `create_api_key`, `revoke_api_key` (the browser session only,
so a key can never make or revoke keys); and `save_social_connection`,
`test_social_connection`, `delete_social_connection`, `update_social_settings`
(an admin's browser session only, so a key never handles a Bluesky app
password or a Mastodon token).

`publish_event` also queues the event's social posts: an announcement after
the location's grace period (2 minutes by default) and a reminder at 10:00 on
the day. Unpublishing within the grace period means nothing is posted.

A description that starts with **PUBLIC** changes what the public sees at
once (the site, the feeds, subscribed calendars); one that starts with
**DESTRUCTIVE** cannot be undone. The server's instructions tell the model to
confirm with you before either. The MCP annotations say the same:
`readOnlyHint` on every read, `destructiveHint` on the two destructive tools.

### Images

An MCP tool call is JSON, so it cannot carry a file well, and the server never
fetches an image from a URL (that would let anyone with a key make it fetch
anything). Instead:

1. `create_image_upload {"slug": "sf", "alt": "The bar at Zam Zam"}` returns a
   single-use ticket, valid 10 minutes, as a `curl` command.
2. Claude Code runs it with the local file:
   `curl -sS -H 'Authorization: Bearer bmu_…' -F file=@banner.jpg https://…/api/v1/admin/uploads/…`.
   It answers with the image and its id.
3. `update_event {"id": "…", "bannerId": "…"}` (or `photoId`).

The ticket's secret is in the tool result, so the model sees it; it can upload
one image, once, in the next 10 minutes, and nothing else. A client that cannot
run commands can't upload; use `/admin` or `upload_image` over REST.

## Keeping it cheap for the model

- **Few tools, one line each.** The longer rules live in the `guide` tool:
  `overview`, `publishing` (feeds and calendars), `duplicate`, `times`,
  `images`, `feeds`, `social`, `keys`, `errors`. The server's instructions point there.
- **No output schemas.** Results are compact JSON text.
- **Compact lists.** Event lists give `id`, `title`, `status`, date and time and
  `venueName` unless `detail: true`; `get_*` tools give everything.
- **Cursors.** Lists take `limit` (default 20) and `cursor`; pass `nextCursor`.
- **Errors that say how to fix the call.** A failed call is a tool error
  (`isError`) whose text is the envelope: `{"error":{"code","message","fields"}}`.
  An unknown argument names the ones the tool takes; a wrong id names the list
  tool that gives ids; a refused action says why.

`tools/list` sizes, measured on 2026-11-29 after social posting (compact JSON of the result;
tokens estimated at 3.6 bytes each):

| Server and key | Tools | Bytes | ≈ Tokens |
|---|---|---|---|
| `/mcp` | 7 | 2,472 | 690 |
| `/admin/mcp`, read-only preset | 11 | 3,991 | 1,110 |
| `/admin/mcp`, `events:write` only | 13 | 6,779 | 1,880 |
| `/admin/mcp`, all (admin organizer) | 29 | 12,798 | 3,550 |

`TestMCP` fails if the public list passes 3,000 bytes or the full admin list
13,000 (11,500 before the seven social tools). Run `MCP_TOOLS_DUMP=<dir> go test ./internal/operations -run TestMCP`
to write each list to a file.

## Examples

```
> What's the next SF Beer?
next_event {"slug": "sf"}

> Plan January from December's event, at Zam Zam.
guide {"topic": "duplicate"}
duplicate_event {"id": "…"}
update_event {"id": "<copy>", "newVenue": {"name": "Zam Zam", "address": "1633 Haight St"}}
(ask) publish_event {"id": "<copy>"}
```

## Code

`internal/mcpserver` (both servers), over `internal/apiv1`'s registry. The SDK
is `github.com/modelcontextprotocol/go-sdk` v1.8.0. Tests:
`internal/operations/mcp_test.go` (initialize, `tools/list` per scope, calls,
errors, and the parity of every operation across REST, OpenAPI and MCP).
