# Beer Beer Beer Me

The website for [beerbeerbeer.me](https://www.beerbeerbeer.me/) and **SF Beer**, a monthly social for Swift developers (or anyone, really) that meets at a different bar each month.

> **Status: planning.** This repository replaces the static site and CGI feeds in `brennanMKE/beerbeerbeer.me`. See [PRD.md](PRD.md) for the plan. No code yet.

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
- **PostgreSQL** for chapters, venues, events and the social-post outbox
- **[Portiko](https://github.com/Kolonnade/Portiko)**, embedded, for passkey-only organizer sign-in
- **[Poikile](https://github.com/Kolonnade/Poikile)** for images on S3
- Automatic posts to **Bluesky** and **Mastodon**

## Development

Planned (see PRD §6 and §8):

```sh
cp .env.example .env          # fill in DATABASE_URL, keys, STORAGE_DIR
createdb beerme
(cd web && npm install && npm run build)
go run ./cmd/beerme
```

Needs Go 1.26+, Node 22+, and PostgreSQL 16+. In development, images go to a local directory (`STORAGE_DIR`) instead of S3, and social posting runs in dry-run mode.

## License

MIT. See [LICENSE](LICENSE).
