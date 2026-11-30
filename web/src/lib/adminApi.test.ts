import { describe, expect, it } from 'vitest';
import { formFrom, formProblem, groupEvents, type AdminEvent, type ChapterInfo } from './adminApi';

const chapter: ChapterInfo = {
  id: 'c', slug: 'sf', name: 'SF Beer', timeZone: 'America/Los_Angeles', defaultStart: '18:00', defaultEnd: '20:00', url: '',
};

function ev(id: string, status: AdminEvent['status'], date: string, upcoming: boolean): AdminEvent {
  return {
    id, title: id, status, date, start: '18:00', end: '20:00', when: '', venue: null, bannerId: null, photoId: null,
    notes: '', lumaUrl: '', sequence: 0, publishedAt: null, updatedAt: '', url: '', upcoming,
  };
}

describe('groupEvents', () => {
  it('splits drafts, upcoming soonest first, and past newest first', () => {
    const g = groupEvents([
      ev('old', 'published', '2025-01-14', false),
      ev('next', 'published', '2026-12-08', true),
      ev('later', 'cancelled', '2027-01-12', true),
      ev('draft', 'draft', '2027-02-09', true),
      ev('newer', 'published', '2026-11-10', false),
    ]);
    expect(g.drafts.map((e) => e.id)).toEqual(['draft']);
    expect(g.upcoming.map((e) => e.id)).toEqual(['next', 'later']);
    expect(g.past.map((e) => e.id)).toEqual(['newer', 'old']);
  });
});

describe('form', () => {
  it('starts a new event at the chapter default times', () => {
    const f = formFrom(null, chapter);
    expect([f.start, f.end, f.date]).toEqual(['18:00', '20:00', '']);
  });
  it('explains what is missing', () => {
    const f = formFrom(null, chapter);
    expect(formProblem(f)).toBe('Choose a venue, or add a new one.');
    f.venueId = 'v';
    expect(formProblem(f)).toBe('Choose a date.');
    f.date = '2026-12-08';
    expect(formProblem(f)).toBeNull();
    f.lumaUrl = 'https://example.com/x';
    expect(formProblem(f)).toMatch(/Luma/);
    f.lumaUrl = 'https://luma.com/abc';
    f.venueId = '';
    f.newVenue = { name: ' ', address: '', yelp: '', map: '' };
    expect(formProblem(f)).toBe('The new venue needs a name.');
  });
});
