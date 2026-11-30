import { describe, expect, it } from 'vitest';
import { graphemes, hashtagProblem, mastodonLength, parseHashtags, postChecks, postLength, unknownPlaceholders, type Post } from './social';

describe('post length', () => {
  it('counts graphemes for Bluesky, as the server does', () => {
    expect(graphemes('café')).toBe(4);
    expect(graphemes('café')).toBe(4);
    expect(graphemes('\u{1F469}‍\u{1F469}‍\u{1F467}')).toBe(1);
    expect(graphemes('\u{1F1FA}\u{1F1F8}'.repeat(300))).toBe(300);
    expect(postLength('bluesky', '🍺'.repeat(301))).toBe(301);
  });

  it('counts a Mastodon link as 23, and trailing punctuation as text', () => {
    const url = 'https://www.beerbeerbeer.me/sf/#event-' + '1'.repeat(36);
    expect(mastodonLength('Hi ' + url)).toBe(3 + 23);
    expect(mastodonLength('See ' + url + '.')).toBe(4 + 23 + 1);
    expect(mastodonLength('é'.repeat(10))).toBe(10);
  });
});

describe('settings checks', () => {
  it('reads hashtags as typed', () => {
    expect(parseHashtags('#SanFrancisco, #swiftlang')).toEqual(['sanfrancisco', 'swiftlang']);
    expect(hashtagProblem(['a', 'b', 'c'])).toMatch(/at most 2/);
    expect(hashtagProblem(['123'])).toMatch(/not a hashtag/);
    expect(hashtagProblem(['sanfrancisco', 'swiftlang'])).toBe('');
  });

  it('finds unknown placeholders', () => {
    expect(unknownPlaceholders('{title} {short_url} {url}', ['{title}', '{url}'])).toEqual(['{short_url}']);
  });
});

describe('postChecks', () => {
  const LA = 'America/Los_Angeles';
  const post = (network: Post['network'], kind: Post['kind'], state: Post['state'], more: Partial<Post> = {}): Post => ({
    id: network + kind, eventId: 'e', kind, network, body: '', state, scheduledAt: null, attempts: 0, length: 0, limit: 300, updatedAt: '', ...more,
  });

  it('says so when there are no posts, without guessing why', () => {
    expect(postChecks([], LA)).toEqual([{ label: 'Social posts', detail: 'None queued for this event.', state: 'none' }]);
    expect(postChecks([post('bluesky', 'announce', 'cancelled')], LA)[0].state).toBe('none');
  });

  it('sums up each network that has posts, announcement first', () => {
    const checks = postChecks(
      [
        post('bluesky', 'reminder', 'scheduled', { scheduledAt: '2026-10-06T10:00:00-07:00' }),
        post('bluesky', 'announce', 'sent', { sentAt: '2026-09-22T18:02:00-07:00' }),
      ],
      LA,
    );
    expect(checks).toEqual([
      { label: 'Bluesky', detail: 'Announcement: sent Tue, Sep 22, 6:02 PM. Day-of reminder: sends Tue, Oct 6, 10:00 AM.', state: 'scheduled' },
    ]);
  });

  it('leads with the worst state', () => {
    const state = (...posts: Post[]) => postChecks(posts, LA).map((c) => c.label + ':' + c.state);
    expect(state(post('bluesky', 'announce', 'sent'), post('mastodon', 'announce', 'failed', { attempts: 2 }))).toEqual(['Bluesky:sent', 'Mastodon:failed']);
    expect(state(post('bluesky', 'announce', 'draft'), post('bluesky', 'reminder', 'scheduled'))).toEqual(['Bluesky:draft']);
    expect(state(post('mastodon', 'announce', 'sending'))).toEqual(['Mastodon:scheduled']);
  });
});
