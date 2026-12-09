<!--
  How an organizer's agent or script uses the site with an API key: making
  the key, the REST API with curl, the two MCP servers, and limits and
  errors. The full reference is docs/api.md and docs/mcp.md in the repo.
-->
<script lang="ts">
  import { scopes } from '../../lib/apiKeys';
  import { link } from './router.svelte';

  const origin = typeof location === 'undefined' ? '' : location.origin;
</script>

<h2>Docs: the API and MCP</h2>
<p class="muted">
  Everything you can do here, an agent such as Claude or a script can do too, with an API key. The REST API and the
  MCP servers run the same operations with the same rules.
</p>

<section aria-labelledby="d-key">
  <h3 id="d-key">1. Make an API key</h3>
  <p>
    Make one at <a href="/admin/keys" onclick={link}>API keys</a>. A key acts as you, can do only what you allow, and
    is shown once, so copy it straight into your shell. Make one key per place it runs (“Claude Code on my laptop”),
    so the audit log says which one acted. Keys expire after 30, 90 or 365 days; revoke one at once if it may have
    leaked.
  </p>
  <p>What each scope allows (<em>Read only</em> gives every read scope; <em>Everything</em> gives all of yours):</p>
  <table>
    <thead><tr><th>Scope</th><th>Allows</th></tr></thead>
    <tbody>
      {#each scopes as s (s.id)}
        <tr><td><code>{s.id}</code></td><td>{s.label}{s.adminOnly ? ' (admins only)' : ''}</td></tr>
      {/each}
    </tbody>
  </table>
  <p class="muted small">
    A write scope includes its read scope. Keys can't make or revoke keys, and never see social account credentials:
    those need you, signed in here.
  </p>
</section>

<section aria-labelledby="d-rest">
  <h3 id="d-rest">2. The REST API</h3>
  <p>
    The API lives at <code>{origin}/api/v1</code>, described in full by
    <a href="/api/v1/openapi.json">the OpenAPI document</a>. The public half needs no key and never shows drafts:
  </p>
  <pre>B={origin}
curl $B/api/v1/locations/sf/next-event
curl "$B/api/v1/locations/sf/events?when=past&amp;limit=5"
curl $B/api/v1/events/&lt;id&gt;</pre>
  <p>
    The admin half, under <code>/api/v1/admin/</code>, needs the key in the <code>Authorization</code> header (never
    in a URL):
  </p>
  <pre>export BEERME_API_KEY='bm_…'
H="Authorization: Bearer $BEERME_API_KEY"
curl -H "$H" $B/api/v1/admin/me
curl -H "$H" "$B/api/v1/admin/locations/sf/events?status=draft"

# A draft at an existing venue (18:00–20:00 unless you say otherwise)
curl -H "$H" -H 'Content-Type: application/json' \
     -d '&#123;"date":"2026-12-08","venueId":"…"&#125;' \
     $B/api/v1/admin/locations/sf/events

# Change one field, then publish (public at once)
curl -X PATCH -H "$H" -H 'Content-Type: application/json' \
     -d '&#123;"lumaUrl":"https://luma.com/…"&#125;' $B/api/v1/admin/events/$ID
curl -X POST -H "$H" $B/api/v1/admin/events/$ID/publish

# Next month's draft, same weekday of the same week
curl -X POST -H "$H" $B/api/v1/admin/events/$ID/duplicate

# Upload an image (alt text required), then use it as the banner
curl -H "$H" -F file=@banner.jpg -F 'alt=The bar' $B/api/v1/admin/locations/sf/images</pre>
  <p class="muted small">
    Lists take <code>limit</code> (up to 200) and <code>cursor</code>; pass back <code>nextCursor</code> until it is
    <code>null</code>. Dates are <code>YYYY-MM-DD</code> and times <code>HH:MM</code> in the location's time zone.
    Drafts are private until published; cancel a published event rather than delete it, so calendars hear about it.
  </p>
</section>

<section aria-labelledby="d-mcp">
  <h3 id="d-mcp">3. Connect an agent over MCP</h3>
  <table>
    <thead><tr><th></th><th>Public</th><th>Admin</th></tr></thead>
    <tbody>
      <tr><td>URL</td><td><code>{origin}/mcp</code></td><td><code>{origin}/admin/mcp</code></td></tr>
      <tr><td>Key</td><td>none</td><td><code>Authorization: Bearer bm_…</code></td></tr>
      <tr><td>Tools</td><td>7, read-only</td><td>up to 29, only those the key's scopes allow</td></tr>
    </tbody>
  </table>
  <p><strong>Claude Code.</strong> The public server, safe to share:</p>
  <pre>claude mcp add --transport http beerme {origin}/mcp</pre>
  <p>The admin server, with your key:</p>
  <pre>export BEERME_API_KEY='bm_…'
claude mcp add --transport http beerme-admin {origin}/admin/mcp \
  --header "Authorization: Bearer $BEERME_API_KEY"</pre>
  <p>
    Your shell fills in the key, so it is saved in your own Claude Code config. Never add it with
    <code>--scope project</code>, which writes the key into <code>.mcp.json</code> where it gets committed. To share
    the setup in a repo, check in a <code>.mcp.json</code> that reads the key from your environment:
  </p>
  <pre>&#123;
  "mcpServers": &#123;
    "beerme-admin": &#123;
      "type": "http",
      "url": "{origin}/admin/mcp",
      "headers": &#123; "Authorization": "Bearer $&#123;BEERME_API_KEY&#125;" &#125;
    &#125;
  &#125;
&#125;</pre>
  <p>Check with <code>claude mcp list</code>, then ask Claude to “call whoami”: it answers with the key's name, scopes and expiry.</p>
  <p>
    <strong>Claude on the web and the desktop app.</strong> Add the public server as a custom connector with its URL,
    <code>{origin}/mcp</code>. The admin server needs the key in a header, which custom connectors can't send, so use
    it from Claude Code or another client that sets headers.
  </p>
  <p class="muted small">
    Tools whose description starts with <strong>PUBLIC</strong> (publish, cancel, send a social post) change what
    everyone sees at once, and <strong>DESTRUCTIVE</strong> ones (delete a draft, remove an organizer) can't be undone;
    Claude is told to confirm with you before either. To add an image, the <code>create_image_upload</code> tool
    gives Claude Code a one-time <code>curl</code> command to upload a local file.
  </p>
  <p class="muted small">
    To rotate a key: make the new one, <code>claude mcp remove beerme-admin</code>, add it again with the new key, then
    revoke the old one.
  </p>
</section>

<section aria-labelledby="d-limits">
  <h3 id="d-limits">4. Rate limits and errors</h3>
  <ul>
    <li>Public API and <code>/mcp</code>: 120 requests a minute per IP, shared.</li>
    <li>Admin API and <code>/admin/mcp</code>: 300 a minute per key, shared.</li>
    <li>Ten failed key checks a minute from one IP are also limited.</li>
  </ul>
  <p>Every error has one shape; branch on <code>code</code>, not on the message:</p>
  <pre>&#123;"error": &#123;"code": "validation", "message": "Give a date as YYYY-MM-DD…", "fields": &#123;"date": "…"&#125;&#125;&#125;</pre>
  <table>
    <thead><tr><th>Status</th><th><code>code</code></th><th>Means</th></tr></thead>
    <tbody>
      <tr><td>400</td><td><code>validation</code></td><td><code>fields</code> names each field at fault; unknown fields are refused</td></tr>
      <tr><td>401</td><td><code>unauthorized</code></td><td>no key, or one that is wrong, revoked or expired</td></tr>
      <tr><td>403</td><td><code>forbidden</code></td><td>the key lacks the scope, or the action needs you signed in here</td></tr>
      <tr><td>404</td><td><code>not_found</code></td><td>the message names the list that gives the ids</td></tr>
      <tr><td>409</td><td><code>conflict</code></td><td>the event's state refuses it, such as publishing a published event</td></tr>
      <tr><td>413</td><td><code>too_large</code></td><td>a body over 64 KB, or an image over 15 MB</td></tr>
      <tr><td>429</td><td><code>rate_limited</code></td><td>wait <code>Retry-After</code> seconds</td></tr>
    </tbody>
  </table>
  <p class="muted small">Over MCP, a failed call is a tool error whose text is the same envelope.</p>
</section>

<style>
  h2 {
    margin: 0;
    font-size: 22px;
  }
  h3 {
    margin: 26px 0 8px;
    font-size: 17px;
  }
  section p,
  section ul {
    font-size: 14px;
    line-height: 1.5;
  }
  code {
    font-size: 12px;
    overflow-wrap: anywhere;
  }
  pre {
    margin: 4px 0 12px;
    padding: 10px;
    border-radius: 8px;
    background: var(--sunken);
    font-family: var(--mono);
    font-size: 12px;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  table {
    width: 100%;
    margin: 4px 0 12px;
    border-collapse: collapse;
    font-size: 13px;
  }
  th,
  td {
    padding: 6px 8px;
    border-bottom: 1px solid var(--border);
    text-align: left;
    vertical-align: top;
  }
  th {
    font-weight: 600;
    color: var(--muted);
  }
  .small {
    font-size: 13px;
  }
</style>
