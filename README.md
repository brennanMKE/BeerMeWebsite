# Beer Beer Beer Me

The website for [beerbeerbeer.me](https://www.beerbeerbeer.me/) and **SF Beer**, a monthly social for Swift developers (or anyone, really) that meets at a different bar each month.

> **Status: in development.** This repository replaces the static site and CGI feeds in `brennanMKE/beerbeerbeer.me`. See [PRD.md](PRD.md) for the plan. The public site, feeds and image serving work; sign-in, admin, social posting, ShortLinks and Luma are next.

## Follow along

- Site: <https://www.beerbeerbeer.me/sf/>
- Calendar: `webcal://www.beerbeerbeer.me/sf/ical`
- RSS: <https://www.beerbeerbeer.me/sf/rss>
- Atom: <https://www.beerbeerbeer.me/sf/atom>
- Bluesky: [@sf.beerbeerbeer.me](https://bsky.app/profile/sf.beerbeerbeer.me)
- Mastodon: coming soon

These URLs are a contract: the rebuild keeps all of them working.

## Stack

- **Go** server, one binary, with the **Svelte** single-page app embedded
- **PostgreSQL** for locations, venues, events and the social-post outbox
- **[Portiko](https://github.com/Kolonnade/Portiko)**, embedded, for passkey-only organizer sign-in
- **[Poikile](https://github.com/Kolonnade/Poikile)** for images on S3
- Automatic posts to **Bluesky** and **Mastodon**

## Development

Needs Go 1.26+, Node 22+, and PostgreSQL 16+.

```sh
cp .env.example .env          # then set COOKIE_KEY (openssl rand -hex 32)
createdb beerme
make build                    # builds web/ and bin/beerme
./bin/beerme import-legacy ../beerbeerbeer.me   # once: events and images from the old site
./bin/beerme                  # http://localhost:8090/sf/
```

For live-reloading frontend work, run the Go server and `cd web && npm run dev` (Vite on :5173, proxying to :8090).

Images go to `STORAGE_DIR` in development and to S3 through Poikile in production. See [docs/configuration.md](docs/configuration.md).

`make test` runs the Go tests against a throwaway database on the local PostgreSQL (`TEST_DATABASE_URL` to point elsewhere) and the web tests; `make check` runs vet, staticcheck and svelte-check.

## License

MIT. See [LICENSE](LICENSE).
