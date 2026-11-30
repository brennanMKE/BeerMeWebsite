// The organizers' API (internal/admin). Mirrors its JSON views.

export interface LocationInfo {
  id: string;
  slug: string;
  name: string;
  timeZone: string;
  defaultStart: string;
  defaultEnd: string;
  url: string;
}

export interface VenueInfo {
  id: string;
  name: string;
  address: string;
  yelp: string;
  map: string;
  photoId: string | null;
  events: number;
}

export interface ImageInfo {
  id: string;
  thumb: string;
  card: string;
  alt: string;
  filename: string;
  width: number;
  height: number;
}

export type Status = 'draft' | 'published' | 'cancelled';

export interface AdminEvent {
  id: string;
  title: string;
  status: Status;
  date: string;
  start: string;
  end: string;
  when: string;
  venue: VenueInfo | null;
  bannerId: string | null;
  photoId: string | null;
  banner?: string;
  notes: string;
  lumaUrl: string;
  sequence: number;
  publishedAt: string | null;
  updatedAt: string;
  url: string;
  upcoming: boolean;
}

export interface NewVenue {
  name: string;
  address: string;
  yelp: string;
  map: string;
}

export interface EventInput {
  title: string;
  date: string;
  start: string;
  end: string;
  venueId: string;
  newVenue: NewVenue | null;
  bannerId: string | null;
  photoId: string | null;
  notes: string;
  lumaUrl: string;
}

export type Action = 'publish' | 'unpublish' | 'cancel' | 'reinstate' | 'duplicate';

/** A refused or failed call. `field` names the form field at fault, when the server knows it. */
export class ApiError extends Error {
  constructor(
    message: string,
    readonly status = 0,
    readonly field = '',
  ) {
    super(message);
  }
}

/** The API's error envelope: {"error":{"code","message","fields"}}. */
interface Envelope {
  error?: { code?: string; message?: string; fields?: Record<string, string> };
}

// The organizer screens call the same /api/v1 operations as API keys and
// MCP (docs/api.md), with the browser's session cookie.
export async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response;
  try {
    res = await fetch(path, {
      method,
      headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError("Couldn't reach the server. Check your connection and try again.");
  }
  if (res.status === 401) {
    location.href = '/auth/login?return_to=' + encodeURIComponent(location.pathname);
    throw new ApiError('Signing you in again…', 401);
  }
  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const e = (data as Envelope).error;
    const field = Object.keys(e?.fields ?? {})[0] ?? '';
    throw new ApiError(e?.message || `Something went wrong (HTTP ${res.status}).`, res.status, field);
  }
  return data as T;
}

interface Page<T> {
  items: T[];
  nextCursor: string | null;
}

/** Every page of a list. */
async function all<T>(path: string): Promise<T[]> {
  const out: T[] = [];
  let cursor: string | null = null;
  do {
    const sep: string = path.includes('?') ? '&' : '?';
    const page: Page<T> = await call<Page<T>>('GET', path + sep + 'limit=200' + (cursor ? '&cursor=' + encodeURIComponent(cursor) : ''));
    out.push(...page.items);
    cursor = page.nextCursor;
  } while (cursor);
  return out;
}

const locationPath = (slug: string) => `/api/v1/admin/locations/${encodeURIComponent(slug)}`;
const eventPath = (id: string) => `/api/v1/admin/events/${encodeURIComponent(id)}`;

/** The form as the API takes it: no image is "" (clear it), not null (leave it). */
function wire(input: EventInput) {
  return { ...input, bannerId: input.bannerId ?? '', photoId: input.photoId ?? '' };
}

export const api = {
  location: (slug: string) => call<LocationInfo>('GET', locationPath(slug)),
  events: (slug: string) => all<AdminEvent>(locationPath(slug) + '/events?detail=true'),
  venues: (slug: string) => all<VenueInfo>(locationPath(slug) + '/venues'),
  images: (slug: string) => all<ImageInfo>(locationPath(slug) + '/images'),
  event: (id: string) => call<AdminEvent>('GET', eventPath(id)),
  create: (slug: string, input: EventInput) => call<AdminEvent>('POST', locationPath(slug) + '/events', wire(input)),
  update: (id: string, input: EventInput) => call<AdminEvent>('PATCH', eventPath(id), wire(input)),
  act: (id: string, action: Action) => call<AdminEvent>('POST', `${eventPath(id)}/${action}`),
  /** Deletes a draft; anything else is refused. */
  remove: async (id: string) => {
    await call<unknown>('DELETE', eventPath(id));
  },
  updateVenue: (id: string, input: NewVenue) => call<VenueInfo>('PATCH', `/api/v1/admin/venues/${encodeURIComponent(id)}`, input),
};

/** The form's starting values for a new event or an existing one. */
export function formFrom(e: AdminEvent | null, location: LocationInfo): EventInput {
  if (!e) {
    return {
      title: '', date: '', start: location.defaultStart, end: location.defaultEnd, venueId: '', newVenue: null,
      bannerId: null, photoId: null, notes: '', lumaUrl: '',
    };
  }
  return {
    title: e.title, date: e.date, start: e.start, end: e.end, venueId: e.venue?.id ?? '', newVenue: null,
    bannerId: e.bannerId, photoId: e.photoId, notes: e.notes, lumaUrl: e.lumaUrl,
  };
}

/** The form fields a message can sit beside. The server uses the same names. */
export type Field = 'venue' | 'venue.name' | 'venue.yelp' | 'venue.map' | 'date' | 'start' | 'end' | 'lumaUrl' | 'notes';
export type Errors = Partial<Record<Field, string>>;

/** The order the fields appear in, for "the first problem". */
export const fieldOrder: Field[] = ['venue', 'venue.name', 'venue.yelp', 'venue.map', 'date', 'start', 'end', 'lumaUrl', 'notes'];

const isHTTPS = (u: string) => /^https:\/\/[^\s/]+/.test(u.trim());
const isTime = (t: string) => /^\d{2}:\d{2}$/.test(t);
const minutes = (t: string) => Number(t.slice(0, 2)) * 60 + Number(t.slice(3));

/** Problems with a venue's own fields. */
export function venueErrors(v: NewVenue, isNew = false): Errors {
  const out: Errors = {};
  if (!v.name.trim()) out['venue.name'] = isNew ? 'The new venue needs a name.' : 'The venue needs a name.';
  if (v.yelp.trim() && !isHTTPS(v.yelp)) out['venue.yelp'] = 'The Yelp link must start with https://.';
  if (v.map.trim() && !isHTTPS(v.map)) out['venue.map'] = 'The map link must start with https://.';
  return out;
}

/** True when the end is at or before the start, so the night runs past midnight. */
export function endsNextDay(start: string, end: string): boolean {
  return isTime(start) && isTime(end) && minutes(end) <= minutes(start);
}

/** Every problem the form can show before saving, by field. Mirrors the server's checks. */
export function formErrors(f: EventInput): Errors {
  const out: Errors = {};
  if (f.newVenue) Object.assign(out, venueErrors(f.newVenue, true));
  else if (!f.venueId) out.venue = 'Choose a venue, or add a new one.';
  if (!/^\d{4}-\d{2}-\d{2}$/.test(f.date)) out.date = 'Choose a date.';
  if (!isTime(f.start)) out.start = 'Give a start time.';
  if (!isTime(f.end)) out.end = 'Give an end time.';
  if (isTime(f.start) && isTime(f.end)) {
    const length = minutes(f.end) - minutes(f.start) + (endsNextDay(f.start, f.end) ? 24 * 60 : 0);
    if (length > 12 * 60) out.end = 'An event can last at most 12 hours.';
  }
  if (f.lumaUrl.trim() && !/^https:\/\/(luma\.com|lu\.ma)\/\S+$/.test(f.lumaUrl.trim()))
    out.lumaUrl = 'The Luma link must look like https://luma.com/… or https://lu.ma/….';
  if (f.notes.trim().length > 2000) out.notes = 'Notes can be at most 2,000 characters.';
  return out;
}

/** The first problem the form can show before saving, or null. */
export function formProblem(f: EventInput): string | null {
  const errors = formErrors(f);
  for (const field of fieldOrder) if (errors[field]) return errors[field];
  return null;
}

/** True when the form differs from what was last loaded or saved. */
export function isDirty(f: EventInput, saved: EventInput): boolean {
  return JSON.stringify(f) !== JSON.stringify(saved);
}
