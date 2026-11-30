// Dates as the public page writes them, in the location's time zone, and the
// countdown beside the next event. Plain functions of an instant and a zone.

export interface DayParts {
  weekday: string; // "Tue"
  month: string; // "Oct"
  day: string; // "6"
  year: string; // "2026"
}

/** The calendar day an instant falls on in a zone, or null if either is bad. */
export function dayParts(iso: string, timeZone: string): DayParts | null {
  const d = new Date(iso);
  if (isNaN(d.getTime())) return null;
  try {
    const parts = new Intl.DateTimeFormat('en-US', {
      timeZone, weekday: 'short', month: 'short', day: 'numeric', year: 'numeric',
    }).formatToParts(d);
    const get = (type: string) => parts.find((p) => p.type === type)?.value ?? '';
    return { weekday: get('weekday'), month: get('month'), day: get('day'), year: get('year') };
  } catch {
    return null; // a zone this browser doesn't know
  }
}

/** "Tue, Oct 6" */
export function shortDay(iso: string, timeZone: string): string {
  const p = dayParts(iso, timeZone);
  return p ? `${p.weekday}, ${p.month} ${p.day}` : '';
}

/** "Oct 6, 2026" */
export function dayWithYear(iso: string, timeZone: string): string {
  const p = dayParts(iso, timeZone);
  return p ? `${p.month} ${p.day}, ${p.year}` : '';
}

/** "6 PM", or "6:30 PM" */
export function shortTime(iso: string, timeZone: string): string {
  const d = new Date(iso);
  if (isNaN(d.getTime())) return '';
  try {
    const parts = new Intl.DateTimeFormat('en-US', { timeZone, hour: 'numeric', minute: '2-digit', hour12: true }).formatToParts(d);
    const get = (type: string) => parts.find((p) => p.type === type)?.value ?? '';
    return get('hour') + (get('minute') === '00' ? '' : ':' + get('minute')) + ' ' + get('dayPeriod');
  } catch {
    return '';
  }
}

/** The day number of an instant's calendar date in a zone (days since 1970), and its hour there. */
function localDay(d: Date, timeZone: string): { day: number; hour: number } | null {
  try {
    const parts = new Intl.DateTimeFormat('en-US', {
      timeZone, year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', hourCycle: 'h23',
    }).formatToParts(d);
    const n = (type: string) => Number(parts.find((p) => p.type === type)?.value);
    const day = Date.UTC(n('year'), n('month') - 1, n('day')) / 86_400_000;
    const hour = n('hour');
    return Number.isFinite(day) && Number.isFinite(hour) ? { day, hour } : null;
  } catch {
    return null;
  }
}

/**
 * How soon an event is, by the calendar where it happens: "Happening now",
 * "Tonight" (from 5 PM) or "Today", "Tomorrow", "In 5 days". Empty once it is
 * over, or when the dates or the zone can't be read; the page then shows the
 * date alone.
 */
export function countdown(startsAt: string, endsAt: string, timeZone: string, now: Date = new Date()): string {
  const start = new Date(startsAt);
  const end = new Date(endsAt);
  if (isNaN(start.getTime()) || isNaN(now.getTime())) return '';
  const over = isNaN(end.getTime()) ? start.getTime() : end.getTime();
  if (now.getTime() >= over) return '';
  if (now.getTime() >= start.getTime()) return 'Happening now';
  const a = localDay(now, timeZone);
  const b = localDay(start, timeZone);
  if (!a || !b) return '';
  const days = b.day - a.day;
  if (days <= 0) return b.hour >= 17 ? 'Tonight' : 'Today';
  if (days === 1) return 'Tomorrow';
  return `In ${days} days`;
}
