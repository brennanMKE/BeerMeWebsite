// What the organizers' screens decide and say: dates as the public page
// writes them, the live preview, the list's plan, and the confirm copy.
// Plain functions, so the components stay markup and wiring.

import type { Action, AdminEvent, EventInput, ImageInfo, NewVenue, VenueInfo } from './adminApi';

// ---- dates, written the way the server writes them (internal/api, internal/feeds)

/** A form date (2026-12-08) as a UTC date, or null. */
export function parseDate(date: string): Date | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(date);
  if (!m) return null;
  const d = new Date(Date.UTC(+m[1], +m[2] - 1, +m[3]));
  return d.getUTCMonth() === +m[2] - 1 ? d : null;
}

const fmt = (d: Date, o: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat('en-US', { timeZone: 'UTC', ...o }).format(d);

/** "Tuesday, December 8, 2026" */
export function longDate(date: string): string {
  const d = parseDate(date);
  return d ? fmt(d, { weekday: 'long', month: 'long', day: 'numeric', year: 'numeric' }) : '';
}

/** "Tue, Dec 8" */
export function shortDay(date: string): string {
  const d = parseDate(date);
  return d ? `${fmt(d, { weekday: 'short' })}, ${fmt(d, { month: 'short' })} ${d.getUTCDate()}` : '';
}

function clock(time: string, minutesAlways: boolean): { text: string; half: string } | null {
  const m = /^(\d{2}):(\d{2})$/.exec(time);
  if (!m) return null;
  const h = +m[1];
  const text = String(h % 12 || 12) + (minutesAlways || m[2] !== '00' ? ':' + m[2] : '');
  return { text, half: h < 12 ? 'AM' : 'PM' };
}

/** "Tuesday, 12/8, 6PM", or "…, 6:30PM" */
export function shortWhen(date: string, start: string): string {
  const d = parseDate(date);
  const c = clock(start, false);
  if (!d || !c) return '';
  return `${fmt(d, { weekday: 'long' })}, ${d.getUTCMonth() + 1}/${d.getUTCDate()}, ${c.text}${c.half}`;
}

/** "6:00 – 8:00 PM", or "11:00 AM – 1:00 PM" across noon or midnight. */
export function timeRange(start: string, end: string): string {
  const s = clock(start, true);
  const e = clock(end, true);
  if (!s || !e) return '';
  return (s.half === e.half ? s.text : `${s.text} ${s.half}`) + ` – ${e.text} ${e.half}`;
}

const ordinals = ['first', 'second', 'third', 'fourth', 'fifth'];

/** "the second Tuesday of December": the monthly pattern a date falls on. */
export function weekdayOfMonth(date: string): string {
  const d = parseDate(date);
  if (!d) return '';
  return `the ${ordinals[Math.floor((d.getUTCDate() - 1) / 7)]} ${fmt(d, { weekday: 'long' })} of ${fmt(d, { month: 'long' })}`;
}

/** Whole days from today to a form date: 0 today, 1 tomorrow, negative in the past. */
export function daysUntil(date: string, today: Date = new Date()): number | null {
  const d = parseDate(date);
  if (!d) return null;
  return Math.round((d.getTime() - Date.UTC(today.getFullYear(), today.getMonth(), today.getDate())) / 86_400_000);
}

/** "today", "tomorrow", "in 9 days", "yesterday", "9 days ago" */
export function relativeDay(days: number): string {
  if (days === 0) return 'today';
  if (days === 1) return 'tomorrow';
  if (days === -1) return 'yesterday';
  return days > 0 ? `in ${days} days` : `${-days} days ago`;
}

/** An instant as "Nov 3, 2026, 4:12 PM" in the location's zone. */
export function stamp(iso: string | null, timeZone: string): string {
  if (!iso) return '';
  const d = new Date(iso);
  if (isNaN(d.getTime())) return '';
  return new Intl.DateTimeFormat('en-US', {
    timeZone, month: 'short', day: 'numeric', year: 'numeric', hour: 'numeric', minute: '2-digit',
  }).format(d).replace(/ /g, ' '); // newer ICU puts a narrow no-break space before PM
}

// ---- the live preview

/** The public map link: the venue's own, else a search for its address (feeds.MapURL). */
export function mapURL(v: NewVenue): string {
  if (v.map.trim()) return v.map.trim();
  if (!v.address.trim()) return '';
  return 'https://maps.apple.com/?q=' + encodeURIComponent(`${v.name.trim()}, ${v.address.trim()}`).replace(/%20/g, '+');
}

/** What the public page will show for the form as it stands. */
export interface Preview {
  heading: string; // the name over the photo: the venue
  listTitle: string; // the name in the events list: the title, else the venue
  date: string;
  day: string; // "Tue, Dec 8", as the page's photo carries it
  timeRange: string;
  when: string;
  address: string;
  map: string;
  yelp: string;
  luma: string;
  notes: string;
  banner: ImageInfo | null;
  photo: ImageInfo | null;
}

export function previewOf(f: EventInput, venues: VenueInfo[], images: ImageInfo[]): Preview {
  const saved = venues.find((v) => v.id === f.venueId) ?? null;
  const venue: NewVenue | null = f.newVenue ?? saved;
  const image = (id: string | null | undefined) => images.find((i) => i.id === id) ?? null;
  // An event without its own image shows its venue's photo.
  const fallback = f.newVenue ? null : image(saved?.photoId);
  const name = venue?.name.trim() ?? '';
  return {
    heading: name || f.title.trim(),
    listTitle: f.title.trim() || name,
    date: longDate(f.date),
    day: shortDay(f.date),
    timeRange: timeRange(f.start, f.end),
    when: shortWhen(f.date, f.start),
    address: venue?.address.trim() ?? '',
    map: venue ? mapURL(venue) : '',
    yelp: venue?.yelp.trim() ?? '',
    // Only a link the server would accept gets its button.
    luma: /^https:\/\/(luma\.com|lu\.ma)\/\S+$/.test(f.lumaUrl.trim()) ? f.lumaUrl.trim() : '',
    notes: f.notes.trim(),
    banner: image(f.bannerId) ?? fallback,
    photo: image(f.photoId) ?? fallback,
  };
}

// ---- the list

/** What an event still lacks before it reads well on the public page. */
export function missing(e: AdminEvent): string[] {
  const out: string[] = [];
  if (!e.venue) out.push('a venue');
  else if (!e.venue.address) out.push('the address');
  if (!e.banner) out.push('a banner image');
  if (!e.lumaUrl) out.push('a Luma link');
  return out;
}

/** "Nov 10, 2026": a form date for a table column. */
export function shortDate(date: string): string {
  const d = parseDate(date);
  return d ? fmt(d, { month: 'short', day: 'numeric', year: 'numeric' }) : '';
}

/** One line of the next event's readiness: what is set, or what its absence costs. */
export interface Check {
  label: string;
  detail: string;
  state: 'ready' | 'missing';
}

/**
 * What the public page has for an event, item by item, from the event
 * itself. The items are the ones missing() names, so the two agree.
 */
export function readiness(e: AdminEvent): Check[] {
  const out: Check[] = [];
  if (!e.venue) {
    out.push({ label: 'Venue', detail: 'No venue chosen yet.', state: 'missing' });
  } else {
    out.push({ label: 'Venue', detail: e.venue.name, state: 'ready' });
    out.push(
      e.venue.address
        ? { label: 'Address', detail: e.venue.address, state: 'ready' }
        : { label: 'Address', detail: 'None, so the page cannot say where it is or link to a map.', state: 'missing' },
    );
  }
  out.push(
    e.banner
      ? { label: 'Banner', detail: 'A photo leads the page.', state: 'ready' }
      : { label: 'Banner', detail: "None, so the page falls back to the location's banner.", state: 'missing' },
  );
  out.push(
    e.lumaUrl
      ? { label: 'Luma', detail: e.lumaUrl.replace(/^https:\/\//, ''), state: 'ready' }
      : { label: 'Luma', detail: 'No link, so the page has no RSVP button.', state: 'missing' },
  );
  return out;
}

export interface Plan {
  next: AdminEvent | null; // what the public page leads with
  drafts: AdminEvent[];
  upcoming: AdminEvent[]; // announced, other than the next one
  past: AdminEvent[]; // newest first
  latest: AdminEvent | null; // the announced event to copy for next month
}

const at = (e: AdminEvent) => e.date + e.start;

/** Sorts the events into the list's sections and picks the one to lead with. */
export function plan(events: AdminEvent[]): Plan {
  const byDate = [...events].sort((a, b) => at(a).localeCompare(at(b)));
  const live = byDate.filter((e) => e.status !== 'draft');
  const ahead = live.filter((e) => e.upcoming);
  const next = ahead.find((e) => e.status === 'published') ?? null;
  return {
    next,
    drafts: byDate.filter((e) => e.status === 'draft'),
    upcoming: ahead.filter((e) => e !== next),
    past: live.filter((e) => !e.upcoming).reverse(),
    latest: live.filter((e) => e.status === 'published').at(-1) ?? null,
  };
}

/** Where an event stands, in a line: what the public sees, and when it last changed. */
export function standing(e: AdminEvent, timeZone: string): string {
  const saved = stamp(e.updatedAt, timeZone);
  const last = saved ? ` Last saved ${saved}.` : '';
  switch (e.status) {
    case 'draft':
      return (e.publishedAt ? 'A draft again: off the site and the feeds.' : 'A draft: only organizers can see it.') + last;
    case 'published': {
      const since = stamp(e.publishedAt, timeZone);
      return (e.upcoming ? 'On the site, in the feeds and in calendars' : 'Listed under past events') + (since ? ` since ${since}.` : '.') + last;
    }
    case 'cancelled':
      return 'Shown as cancelled on the site, in the feeds and in calendars.' + last;
  }
}

// ---- confirm copy: say what will happen in public before it does

export interface Ask {
  title: string;
  body: string;
  confirm: string;
  cancel?: string;
  danger?: boolean;
}

export type Deed = Action | 'delete';

/** The question to ask before an action, or null when it needs none. */
export function confirmCopy(action: Deed, e: AdminEvent, unsaved = false): Ask | null {
  const also = unsaved ? ' Your unsaved changes are saved first.' : '';
  switch (action) {
    case 'publish':
      return {
        title: `Publish ${e.title}?`,
        body:
          `It goes on the public page, the feeds and subscribed calendars right away, for ${e.when}.` +
          (e.upcoming ? '' : ' That date has passed, so it is listed under past events.') +
          also,
        confirm: unsaved ? 'Save and publish' : 'Publish',
      };
    case 'unpublish':
      return {
        title: `Unpublish ${e.title}?`,
        body:
          'It comes off the public page and the feeds, and is a draft again. If the night is called off, cancel it instead: ' +
          'then calendars show it as cancelled rather than dropping it.' +
          also,
        confirm: 'Unpublish',
      };
    case 'cancel':
      return {
        title: `Cancel ${e.title}?`,
        body: `${e.when} stays on the site and in the feeds, marked cancelled, so subscribers hear about it. You can reinstate it later.` + also,
        confirm: 'Cancel the event',
        cancel: 'Keep it on',
        danger: true,
      };
    case 'reinstate':
      return {
        title: `Reinstate ${e.title}?`,
        body: `It is on again for ${e.when}: on the site, in the feeds and in subscribed calendars.` + also,
        confirm: 'Reinstate',
      };
    case 'delete':
      return {
        title: 'Delete this draft?',
        body: `The draft of ${e.title} for ${e.when} is removed for good. Nothing public changes.`,
        confirm: 'Delete draft',
        cancel: 'Keep it',
        danger: true,
      };
    default:
      return null;
  }
}

/** What to say once an action is done; `e` is the event as it is afterwards. */
export function doneMessage(action: Deed, e: AdminEvent): string {
  switch (action) {
    case 'publish':
      return 'Published. It is on the site, in the feeds and in subscribed calendars.';
    case 'unpublish':
      return 'Unpublished. It is a draft again and off the site.';
    case 'cancel':
      return 'Cancelled. Calendars and feeds show it as cancelled.';
    case 'reinstate':
      return 'Reinstated. It is on again.';
    case 'duplicate':
      return `Copied as a draft for ${longDate(e.date)}, ${weekdayOfMonth(e.date)}. Check the date and choose the bar.`;
    case 'delete':
      return 'Draft deleted.';
  }
}
