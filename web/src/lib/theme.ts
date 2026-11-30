// The visitor's color theme: "system" follows prefers-color-scheme, "light"
// and "dark" force one. The choice lives in localStorage under "theme"; an
// inline script in index.html applies it before the first paint, and this
// module keeps it in step when the visitor changes it.

export type Theme = 'system' | 'light' | 'dark';

export const THEMES: Theme[] = ['system', 'light', 'dark'];

const KEY = 'theme';

// The browser chrome's colors (app.css's --bg in each theme).
export const THEME_COLORS = { light: '#f4f5f7', dark: '#0f1114' } as const;

// localStorage can be missing or throw (private windows, blocked storage).
function storage(): Storage | null {
  try {
    return globalThis.localStorage ?? null;
  } catch {
    return null;
  }
}

export function storedTheme(s: Storage | null = storage()): Theme {
  try {
    const t = s?.getItem(KEY);
    return t === 'light' || t === 'dark' ? t : 'system';
  } catch {
    return 'system';
  }
}

export function saveTheme(t: Theme, s: Storage | null = storage()): void {
  try {
    if (t === 'system') s?.removeItem(KEY);
    else s?.setItem(KEY, t);
  } catch {
    // Not saved; the theme still applies to this page.
  }
}

// applyTheme sets <html data-theme> and the theme-color meta tags, which
// otherwise follow the system through their media queries.
export function applyTheme(t: Theme, doc: Document = document): void {
  const root = doc.documentElement;
  if (t === 'system') delete root.dataset.theme;
  else root.dataset.theme = t;
  for (const m of doc.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]')) {
    const dark = (m.getAttribute('media') ?? '').includes('dark');
    m.content = t === 'system' ? THEME_COLORS[dark ? 'dark' : 'light'] : THEME_COLORS[t];
  }
}

export function setTheme(t: Theme): void {
  saveTheme(t);
  applyTheme(t);
}
