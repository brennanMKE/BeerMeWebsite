import { beforeEach, describe, expect, it } from 'vitest';
import { applyTheme, saveTheme, storedTheme } from './theme';

// An in-memory Storage; jsdom's localStorage is not always there.
function memory(): Storage {
  const m = new Map<string, string>();
  return {
    getItem: (k: string) => m.get(k) ?? null,
    setItem: (k: string, v: string) => void m.set(k, v),
    removeItem: (k: string) => void m.delete(k),
  } as Storage;
}

describe('theme storage', () => {
  let s: Storage;
  beforeEach(() => (s = memory()));

  it('defaults to system', () => {
    expect(storedTheme(s)).toBe('system');
    expect(storedTheme(null)).toBe('system');
  });
  it('saves light and dark, and forgets system', () => {
    saveTheme('dark', s);
    expect(s.getItem('theme')).toBe('dark');
    expect(storedTheme(s)).toBe('dark');
    saveTheme('light', s);
    expect(storedTheme(s)).toBe('light');
    saveTheme('system', s);
    expect(s.getItem('theme')).toBeNull();
    expect(storedTheme(s)).toBe('system');
  });
  it('ignores unknown values', () => {
    s.setItem('theme', 'sepia');
    expect(storedTheme(s)).toBe('system');
  });
  it('survives storage that throws', () => {
    const broken = {
      getItem() {
        throw new Error('blocked');
      },
      setItem() {
        throw new Error('blocked');
      },
    } as unknown as Storage;
    expect(storedTheme(broken)).toBe('system');
    expect(() => saveTheme('dark', broken)).not.toThrow();
  });
});

describe('applyTheme', () => {
  beforeEach(() => {
    document.head.innerHTML =
      '<meta name="theme-color" content="#f4f5f7" media="(prefers-color-scheme: light)">' +
      '<meta name="theme-color" content="#0f1114" media="(prefers-color-scheme: dark)">';
  });
  const colors = () =>
    [...document.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]')].map((m) => m.content);

  it('forces a theme on <html> and the browser chrome', () => {
    applyTheme('dark');
    expect(document.documentElement.dataset.theme).toBe('dark');
    expect(colors()).toEqual(['#0f1114', '#0f1114']);
  });
  it('returns to the system theme', () => {
    applyTheme('light');
    applyTheme('system');
    expect(document.documentElement.dataset.theme).toBeUndefined();
    expect(colors()).toEqual(['#f4f5f7', '#0f1114']);
  });
});
