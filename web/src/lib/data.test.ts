import { describe, expect, it } from 'vitest';
import { inlineData, slugFromPath } from './data';

describe('slugFromPath', () => {
  it('finds a location slug', () => {
    expect(slugFromPath('/sf/')).toBe('sf');
    expect(slugFromPath('/sf')).toBe('sf');
  });
  it('is null for home and deeper paths', () => {
    expect(slugFromPath('/')).toBeNull();
    expect(slugFromPath('/sf/rss')).toBeNull();
    expect(slugFromPath('/admin/events/1')).toBeNull();
  });
});

describe('inlineData', () => {
  it('reads the inlined page data', () => {
    document.body.innerHTML = '<script id="page-data" type="application/json">{"view":"notfound"}</script>';
    expect(inlineData()).toEqual({ view: 'notfound' });
  });
  it('is null when absent or malformed', () => {
    document.body.innerHTML = '';
    expect(inlineData()).toBeNull();
    document.body.innerHTML = '<script id="page-data" type="application/json">{</script>';
    expect(inlineData()).toBeNull();
  });
});
