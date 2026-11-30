import { describe, expect, it } from 'vitest';
import { countdown, dayParts, dayWithYear, shortDay, shortTime } from './dates';

const LA = 'America/Los_Angeles';
// Fieldwork: Tuesday, October 6, 2026, 6 to 8 PM Pacific (UTC-7).
const start = '2026-10-06T18:00:00-07:00';
const end = '2026-10-06T20:00:00-07:00';
const at = (iso: string) => new Date(iso);

describe('dates in the location zone', () => {
  it('writes the day, whatever zone the visitor is in', () => {
    expect(dayParts(start, LA)).toEqual({ weekday: 'Tue', month: 'Oct', day: '6', year: '2026' });
    expect(shortDay(start, LA)).toBe('Tue, Oct 6');
    expect(dayWithYear(start, LA)).toBe('Oct 6, 2026');
    // 6 PM Pacific is already Wednesday in Tokyo; the page says Tuesday.
    expect(shortDay('2026-10-07T01:00:00Z', LA)).toBe('Tue, Oct 6');
    expect(shortDay('2026-10-07T01:00:00Z', 'Asia/Tokyo')).toBe('Wed, Oct 7');
  });

  it('writes the time without empty minutes', () => {
    expect(shortTime(start, LA)).toBe('6 PM');
    expect(shortTime('2026-05-21T18:30:00-07:00', LA)).toBe('6:30 PM');
    expect(shortTime('2026-05-21T11:00:00-07:00', LA)).toBe('11 AM');
  });

  it('is empty for a bad date or an unknown zone', () => {
    expect(dayParts('nope', LA)).toBeNull();
    expect(shortDay(start, 'Mars/Olympus')).toBe('');
    expect(shortTime('', LA)).toBe('');
    expect(dayWithYear(start, 'Mars/Olympus')).toBe('');
  });
});

describe('countdown', () => {
  it('counts calendar days where the event happens', () => {
    expect(countdown(start, end, LA, at('2026-10-01T09:00:00-07:00'))).toBe('In 5 days');
    expect(countdown(start, end, LA, at('2026-10-04T23:59:00-07:00'))).toBe('In 2 days');
    expect(countdown(start, end, LA, at('2026-10-05T00:01:00-07:00'))).toBe('Tomorrow');
    expect(countdown(start, end, LA, at('2026-10-05T23:59:00-07:00'))).toBe('Tomorrow');
  });

  it('says tonight on the day, and today for a daytime event', () => {
    expect(countdown(start, end, LA, at('2026-10-06T00:01:00-07:00'))).toBe('Tonight');
    expect(countdown(start, end, LA, at('2026-10-06T17:59:00-07:00'))).toBe('Tonight');
    expect(countdown('2026-10-06T12:00:00-07:00', '2026-10-06T14:00:00-07:00', LA, at('2026-10-06T08:00:00-07:00'))).toBe('Today');
  });

  it('uses the location day, not the visitor day', () => {
    // 05:00 UTC on the 6th is still the 5th in San Francisco: tomorrow.
    expect(countdown(start, end, LA, at('2026-10-06T05:00:00Z'))).toBe('Tomorrow');
    // 08:00 UTC on the 6th is the 6th there: tonight.
    expect(countdown(start, end, LA, at('2026-10-06T08:00:00Z'))).toBe('Tonight');
  });

  it('says so while it is on, and nothing once it is over', () => {
    expect(countdown(start, end, LA, at('2026-10-06T18:00:00-07:00'))).toBe('Happening now');
    expect(countdown(start, end, LA, at('2026-10-06T19:59:00-07:00'))).toBe('Happening now');
    expect(countdown(start, end, LA, at('2026-10-06T20:00:00-07:00'))).toBe('');
    expect(countdown(start, end, LA, at('2026-11-01T12:00:00-07:00'))).toBe('');
  });

  it('crosses a daylight-saving change without losing a day', () => {
    // Clocks go back on November 1, 2026; Crafty Fox is November 10 (UTC-8).
    const s = '2026-11-10T18:00:00-08:00';
    expect(countdown(s, '2026-11-10T20:00:00-08:00', LA, at('2026-10-31T12:00:00-07:00'))).toBe('In 10 days');
  });

  it('is empty when it cannot tell', () => {
    expect(countdown('nope', end, LA)).toBe('');
    expect(countdown(start, end, 'Mars/Olympus', at('2026-10-01T09:00:00-07:00'))).toBe('');
    // No end time: over once it has started.
    expect(countdown(start, '', LA, at('2026-10-06T18:30:00-07:00'))).toBe('');
  });
});
