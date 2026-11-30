// The organizers' API (internal/admin). Mirrors its JSON views.

export interface ChapterInfo {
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

export class ApiError extends Error {}

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch(path, {
    method,
    headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (res.status === 401) {
    location.href = '/auth/login?return_to=' + encodeURIComponent(location.pathname);
    throw new ApiError('Signing you in again…');
  }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new ApiError(data.error || `Something went wrong (HTTP ${res.status}).`);
  return data as T;
}

const chapterPath = (slug: string) => `/api/admin/chapters/${encodeURIComponent(slug)}`;

export const api = {
  chapter: (slug: string) => call<ChapterInfo>('GET', chapterPath(slug)),
  events: (slug: string) => call<AdminEvent[]>('GET', chapterPath(slug) + '/events'),
  venues: (slug: string) => call<VenueInfo[]>('GET', chapterPath(slug) + '/venues'),
  images: (slug: string) => call<ImageInfo[]>('GET', chapterPath(slug) + '/images'),
  event: (id: string) => call<AdminEvent>('GET', `/api/admin/events/${id}`),
  create: (slug: string, input: EventInput) => call<AdminEvent>('POST', chapterPath(slug) + '/events', input),
  update: (id: string, input: EventInput) => call<AdminEvent>('PUT', `/api/admin/events/${id}`, input),
  act: (id: string, action: Action) => call<AdminEvent>('POST', `/api/admin/events/${id}/${action}`),
};

/** Groups events the way the list shows them: drafts, upcoming (soonest first), past (newest first). */
export function groupEvents(events: AdminEvent[]) {
  const drafts = events.filter((e) => e.status === 'draft').sort((a, b) => a.date.localeCompare(b.date));
  const live = events.filter((e) => e.status !== 'draft');
  const upcoming = live.filter((e) => e.upcoming).sort((a, b) => (a.date + a.start).localeCompare(b.date + b.start));
  const past = live.filter((e) => !e.upcoming).sort((a, b) => (b.date + b.start).localeCompare(a.date + a.start));
  return { drafts, upcoming, past };
}

/** The form's starting values for a new event or an existing one. */
export function formFrom(e: AdminEvent | null, chapter: ChapterInfo): EventInput {
  if (!e) {
    return {
      title: '', date: '', start: chapter.defaultStart, end: chapter.defaultEnd, venueId: '', newVenue: null,
      bannerId: null, photoId: null, notes: '', lumaUrl: '',
    };
  }
  return {
    title: e.title, date: e.date, start: e.start, end: e.end, venueId: e.venue?.id ?? '', newVenue: null,
    bannerId: e.bannerId, photoId: e.photoId, notes: e.notes, lumaUrl: e.lumaUrl,
  };
}

/** A problem the form can show before saving, or null. */
export function formProblem(f: EventInput): string | null {
  if (!f.newVenue && !f.venueId) return 'Choose a venue, or add a new one.';
  if (f.newVenue && !f.newVenue.name.trim()) return 'The new venue needs a name.';
  if (!/^\d{4}-\d{2}-\d{2}$/.test(f.date)) return 'Choose a date.';
  if (!/^\d{2}:\d{2}$/.test(f.start) || !/^\d{2}:\d{2}$/.test(f.end)) return 'Give a start and end time.';
  if (f.lumaUrl && !/^https:\/\/(luma\.com|lu\.ma)\/\S+$/.test(f.lumaUrl.trim()))
    return 'The Luma link must look like https://luma.com/…';
  return null;
}
