# Configuration

The server reads its environment, after filling unset variables from `.env` in the working directory (git-ignored; copy `.env.example`). In production, use the systemd environment file instead.

| Variable | Default | Meaning |
|---|---|---|
| `BASE_URL` | `http://localhost:8090` | Public origin. Feeds, canonical and Open Graph URLs are built from it. Production: `https://www.beerbeerbeer.me`. Chapter subdomains (`sf.beerbeerbeer.me`) are recognized relative to it. |
| `LISTEN_ADDR` | `127.0.0.1:$PORT`, else `127.0.0.1:8090` | Where the server listens; Apache proxies to it. |
| `PORT` | | Port on loopback when `LISTEN_ADDR` is unset. On photon it comes from the port registry's drop-in (8141). |
| `DATABASE_URL` | (required) | PostgreSQL 16+. Migrations run on every start. |
| `COOKIE_KEY` | (required, 32+ chars) | Secret for signed values. `openssl rand -hex 32`. |
| `STORAGE_DIR` | | Development: store images in this directory instead of S3. |
| `BUCKET_PREFIX` | `beerme-dev-` | Poikile bucket name prefix; one bucket per chapter (`<prefix>ch-<chapter uuid>`). Use e.g. `beerme-prod-` in production. |
| `S3_REGION` | `us-west-2` | AWS region for the buckets. |
| `AWS_PROFILE` | | Shared-config profile; otherwise the default credential chain (the EC2 instance role). |
| `S3_ENDPOINT`, `S3_ACCESS_KEY`, `S3_SECRET_KEY` | | An S3-compatible server such as a local MinIO. |
| `PORTIKO_ISSUER` | | The sign-in provider, `https://accounts.beerbeerbeer.me`. Unset turns organizer sign-in off (`/admin` says so). |
| `PORTIKO_CLIENT_ID`, `PORTIKO_CLIENT_SECRET` | | This site's client at the provider (`www-beerbeerbeer`). Required with `PORTIKO_ISSUER`. |
| `ADMIN_EMAIL` | | The first admin: the first sign-in with this verified email becomes an admin organizer. Others join by invitation. |

Sign-in sessions live in the `rp_sessions` table, sealed with a key derived from `COOKIE_KEY`; changing `COOKIE_KEY` signs everyone out.

Later milestones add the social, ShortLinks and Luma variables listed in PRD §8.

## Commands

```sh
beerme                       # serve (migrates first)
beerme migrate               # apply migrations and exit
beerme import-legacy <dir>   # import the old static site (events.json and sf/ images), once
```

## Images in S3

Images go through Poikile into one bucket per chapter. In development they land under `STORAGE_DIR`; in production leave `STORAGE_DIR` unset and the same import (`beerme import-legacy`) or an upload puts them in S3. The runtime role needs `s3:PutObject`, `s3:GetObject`, `s3:DeleteObject`, `s3:DeleteObjectVersion`; creating the bucket also needs the `s3:CreateBucket` family listed in Poikile's README. Browsers never see S3 URLs: images are served by the app at `/media/{id}?size=thumb|card|banner` with a year-long immutable `Cache-Control`.
