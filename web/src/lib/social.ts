// Social posting (docs/social-posts.md): an event's Bluesky and Mastodon
// posts, and a location's accounts and templates. Mirrors internal/social's
// JSON views. Credentials go to the server and never come back.
import { call } from './adminApi';

export type Network = 'bluesky' | 'mastodon';
export type Kind = 'announce' | 'reminder' | 'cancelled';
export type PostState = 'draft' | 'scheduled' | 'sending' | 'sent' | 'failed' | 'cancelled';

export interface Post {
  id: string;
  eventId: string;
  kind: Kind;
  network: Network;
  body: string;
  state: PostState;
  scheduledAt: string | null;
  sentAt?: string;
  remoteUrl?: string;
  attempts: number;
  lastError?: string;
  stale?: boolean;
  edited?: boolean;
  dryRun?: boolean;
  length: number;
  limit: number;
  updatedAt: string;
}

export interface Connection {
  network: Network;
  connected: boolean;
  account?: string;
  service?: string;
  status?: 'unchecked' | 'ok' | 'error';
  accountName?: string;
  lastCheckedAt?: string;
  lastError?: string;
}

export interface SocialSettings {
  templates: Record<Kind, string>;
  defaults: Record<Kind, string>;
  hashtags: string[];
  announceDelayMinutes: number;
  reminderTime: string;
  reviewFirst: boolean;
  placeholders: string[];
}

export interface SocialStatus {
  enabled: boolean;
  dryRun: boolean;
  paused: boolean;
  pausedBy?: 'environment' | 'settings';
  connections?: Connection[];
  settings?: SocialSettings;
}

export interface SettingsInput {
  templates?: Partial<Record<Kind, string>>;
  hashtags?: string[];
  announceDelayMinutes?: number;
  reminderTime?: string;
  reviewFirst?: boolean;
}

export const networkName: Record<Network, string> = { bluesky: 'Bluesky', mastodon: 'Mastodon' };
export const kindName: Record<Kind, string> = { announce: 'Announcement', reminder: 'Day-of reminder', cancelled: 'Cancellation' };
export const limits: Record<Network, number> = { bluesky: 300, mastodon: 500 };

const segmenter = typeof Intl !== 'undefined' && 'Segmenter' in Intl ? new Intl.Segmenter('en', { granularity: 'grapheme' }) : null;

/** Grapheme clusters, as Bluesky counts: a flag or a family emoji is one. */
export function graphemes(s: string): number {
  if (!segmenter) return [...s].length;
  let n = 0;
  for (const _ of segmenter.segment(s)) n++;
  return n;
}

const urlRE = /https?:\/\/\S+/g;

/** Where a link ends: without trailing punctuation, as the server's count. */
function linkEnd(text: string, start: number, end: number): number {
  while (end > start) {
    const c = text[end - 1];
    if ('.,;:!?\'"'.includes(c)) end--;
    else if (c === ')' && !text.slice(start, end).includes('(')) end--;
    else break;
  }
  return end;
}

/** Characters as Mastodon counts: code points, with every link as 23. */
export function mastodonLength(text: string): number {
  let n = 0;
  let last = 0;
  for (const m of text.matchAll(urlRE)) {
    const start = m.index ?? 0;
    const end = linkEnd(text, start, start + m[0].length);
    if (end <= start) continue;
    n += [...text.slice(last, start)].length + 23;
    last = end;
  }
  return n + [...text.slice(last)].length;
}

/** A body's length as its network counts it. */
export function postLength(network: Network, body: string): number {
  return network === 'bluesky' ? graphemes(body) : mastodonLength(body);
}

/** Whether the post can still be changed, sent or skipped. */
export const editable = (p: Post) => p.state === 'draft' || p.state === 'scheduled' || p.state === 'failed';

const when = (iso: string, timeZone: string) =>
  new Intl.DateTimeFormat('en-US', { weekday: 'short', month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit', timeZone }).format(new Date(iso));

/** "Sends Tue, Dec 8, 10:00 AM", "Sent Mon, Dec 1, 6:02 PM", … */
export function postWhen(p: Post, timeZone: string): string {
  switch (p.state) {
    case 'sent':
      return (p.dryRun ? 'Dry run, recorded ' : 'Sent ') + (p.sentAt ? when(p.sentAt, timeZone) : '');
    case 'sending':
      return 'Sending now…';
    case 'scheduled':
      return p.scheduledAt ? 'Sends ' + when(p.scheduledAt, timeZone) : 'Scheduled';
    case 'draft':
      return 'Draft: waits for you to send or schedule it';
    case 'failed':
      return 'Failed after ' + p.attempts + (p.attempts === 1 ? ' try' : ' tries');
    case 'cancelled':
      return 'Not sent';
  }
}

/** A network's posts for one event, summed up for the events list. */
export interface PostCheck {
  label: string;
  detail: string;
  state: 'sent' | 'scheduled' | 'draft' | 'failed' | 'none';
}

const kindOrder: Kind[] = ['announce', 'reminder', 'cancelled'];

/**
 * One line per network that has posts for the event, saying what each post
 * is doing; the worst state leads. With no posts at all, one line says so:
 * the list cannot tell whether an account is connected, so it doesn't guess.
 */
export function postChecks(posts: Post[], timeZone: string): PostCheck[] {
  const live = posts.filter((p) => p.state !== 'cancelled');
  if (live.length === 0) return [{ label: 'Social posts', detail: 'None queued for this event.', state: 'none' }];
  const out: PostCheck[] = [];
  for (const network of ['bluesky', 'mastodon'] as Network[]) {
    const mine = live.filter((p) => p.network === network).sort((a, b) => kindOrder.indexOf(a.kind) - kindOrder.indexOf(b.kind));
    if (mine.length === 0) continue;
    const has = (...states: PostState[]) => mine.some((p) => states.includes(p.state));
    out.push({
      label: networkName[network],
      detail: mine.map((p) => `${kindName[p.kind]}: ${postWhen(p, timeZone).replace(/^./, (c) => c.toLowerCase())}`).join('. ') + '.',
      state: has('failed') ? 'failed' : has('draft') ? 'draft' : has('scheduled', 'sending') ? 'scheduled' : 'sent',
    });
  }
  return out;
}

const slugPath = (slug: string) => `/api/v1/admin/locations/${encodeURIComponent(slug)}/social`;
const postPath = (id: string) => `/api/v1/admin/social-posts/${encodeURIComponent(id)}`;

export const socialApi = {
  posts: async (eventId: string) =>
    (await call<{ items: Post[] }>('GET', `/api/v1/admin/events/${encodeURIComponent(eventId)}/social-posts`)).items,
  update: (id: string, patch: { body?: string; scheduledAt?: string }) => call<Post>('PATCH', postPath(id), patch),
  send: (id: string) => call<Post>('POST', postPath(id) + '/send'),
  skip: (id: string) => call<Post>('POST', postPath(id) + '/skip'),
  status: (slug: string) => call<SocialStatus>('GET', slugPath(slug)),
  settings: (slug: string, input: SettingsInput) => call<SocialStatus>('PATCH', slugPath(slug), input),
  connect: (slug: string, network: Network, input: { account: string; secret?: string; service?: string }) =>
    call<Connection>('POST', `${slugPath(slug)}/${network}`, input),
  test: (slug: string, network: Network) => call<Connection>('POST', `${slugPath(slug)}/${network}/test`),
  disconnect: (slug: string, network: Network) => call<Connection>('DELETE', `${slugPath(slug)}/${network}`),
  pause: (paused: boolean) => call<SocialStatus>('POST', '/api/v1/admin/social/paused', { paused }),
};

/** Hashtags as typed ("#sanfrancisco #swiftlang", or with commas) to the API's list. */
export function parseHashtags(s: string): string[] {
  return s
    .split(/[\s,]+/)
    .map((t) => t.replace(/^#/, '').toLowerCase())
    .filter(Boolean);
}

/** Problems with typed hashtags, or ''. Mirrors the server. */
export function hashtagProblem(tags: string[]): string {
  const bad = tags.find((t) => !/^[\p{Ll}\p{N}_]{1,64}$/u.test(t) || /^\d+$/.test(t));
  if (bad) return `#${bad} is not a hashtag: use letters, digits and _, not only digits.`;
  if (new Set(tags).size > 2) return 'Use at most 2 hashtags.';
  return '';
}

/** Placeholders a template uses that don't exist. */
export function unknownPlaceholders(template: string, known: string[]): string[] {
  return (template.match(/\{[^{}\s]*\}/g) ?? []).filter((p) => !known.includes(p));
}
