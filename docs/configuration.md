# Configuration

The server reads its environment, after filling unset variables from `.env` in the working directory (git-ignored; copy `.env.example`). In production, use the systemd environment file instead.

| Variable | Default | Meaning |
|---|---|---|
| `BASE_URL` | `http://localhost:8090` | Public origin. Feeds, canonical and Open Graph URLs are built from it. Production: `https://www.beerbeerbeer.me`. Location subdomains (`sf.beerbeerbeer.me`) are recognized relative to it. |
| `LISTEN_ADDR` | `127.0.0.1:$PORT`, else `127.0.0.1:8090` | Where the server listens; Apache proxies to it. |
| `PORT` | | Port on loopback when `LISTEN_ADDR` is unset. On photon it comes from the port registry's drop-in (8141). |
| `DATABASE_URL` | (required) | PostgreSQL 16+. Migrations run on every start. |
| `COOKIE_KEY` | (required, 32+ chars) | Secret for signed values. `openssl rand -hex 32`. |
| `STORAGE_DIR` | | Development: store images in this directory instead of S3. |
| `BUCKET_PREFIX` | `beerme-dev-` | Poikile bucket name prefix; one bucket per location (`<prefix>ch-<location uuid>`). Use e.g. `beerme-prod-` in production. |
| `S3_REGION` | `us-west-2` | AWS region for the buckets. |
| `AWS_PROFILE` | | Shared-config profile; otherwise the default credential chain (the EC2 instance role). |
| `S3_ENDPOINT`, `S3_ACCESS_KEY`, `S3_SECRET_KEY` | | An S3-compatible server such as a local MinIO. |
| `PORTIKO_ISSUER` | | The sign-in provider, `https://accounts.beerbeerbeer.me`. Unset turns organizer sign-in off (`/admin` says so). |
| `PORTIKO_CLIENT_ID`, `PORTIKO_CLIENT_SECRET` | | This site's client at the provider (`www-beerbeerbeer`). Required with `PORTIKO_ISSUER`. |
| `ADMIN_EMAIL` | | The first admin: the first sign-in with this verified email becomes an admin organizer. Others join with an invite link an admin makes ([invites.md](invites.md)). |

| `ENCRYPTION_KEY` | | 32 bytes as 64 hex characters (`openssl rand -hex 32`). Seals the saved Bluesky app passwords and Mastodon tokens (AES-256-GCM). Unset turns social connections off; Settings says so and the rest of the site works. Any other value refuses to start. |
| `SOCIAL_DRY_RUN` | off | `1`: the worker logs and records each post as if sent (`dryRun` on the post) and calls no network. Staging (next.beerbeerbeer.me) runs with it. |
| `SOCIAL_PAUSED` | off | `1`: nothing is sent. Overrides the pause switch in Settings, which can't resume over it. |

Sign-in sessions live in the `rp_sessions` table, sealed with a key derived from `COOKIE_KEY`; changing `COOKIE_KEY` signs everyone out.

`ENCRYPTION_KEY` is separate from `COOKIE_KEY` on purpose. Losing or changing
it makes the saved social credentials unreadable: Settings then says the
connection test can't open them, and an admin pastes them again. Keep it in
the vault as `beer_me.prod.photon.beerme.encryption_key`. See
[social-posts.md](social-posts.md).

Later milestones add the ShortLinks and Luma variables listed in PRD §8.

## API and MCP

The REST API at `/api/v1` ([api.md](api.md)) and the MCP servers at `/mcp` and
`/admin/mcp` ([mcp.md](mcp.md)) need no configuration: they run in every
`beerme` and use `BASE_URL` for the URLs they return. API keys are made by
organizers at `/admin/keys` and stored, hashed, in the `api_keys` table; there
is no key in the environment. With sign-in off (`PORTIKO_ISSUER` unset),
`/api/v1/admin/` still accepts API keys, but no one can make one in the
browser.

Rate limits are in memory, per process: 120 requests a minute per IP for the
public API and `/mcp`, 300 a minute per key for the admin API and
`/admin/mcp`, and 10 failed key checks a minute per IP. Behind Apache on
loopback the client IP is the last `X-Forwarded-For` entry.

## Commands

```sh
beerme                       # serve (migrates first)
beerme migrate               # apply migrations and exit
beerme import-legacy <dir>   # import the old static site (events.json and sf/ images), once
```

## Images in S3

Images go through Poikile into one bucket per location. In development they land under `STORAGE_DIR`; in production leave `STORAGE_DIR` unset and the same import (`beerme import-legacy`) or an upload puts them in S3. The runtime role needs `s3:PutObject`, `s3:GetObject`, `s3:DeleteObject`, `s3:DeleteObjectVersion`; creating the bucket also needs the `s3:CreateBucket` family listed in Poikile's README. Browsers never see S3 URLs: images are served by the app at `/media/{id}?size=thumb|card|banner` with a year-long immutable `Cache-Control`.
