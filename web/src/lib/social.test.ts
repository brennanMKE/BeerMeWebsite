import { describe, expect, it } from 'vitest';
import { graphemes, hashtagProblem, mastodonLength, parseHashtags, postLength, unknownPlaceholders } from './social';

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
