import type { PageData } from './types';

// The server inlines the view's data as JSON, so the first render needs no
// request. Without it (the Vite dev server), fetch it from the API.
export function inlineData(doc: Document = document): PageData | null {
  const el = doc.getElementById('page-data');
  if (!el?.textContent) return null;
  try {
    return JSON.parse(el.textContent) as PageData;
  } catch {
    return null;
  }
}

/** The location slug in a path such as "/sf/", or null for "/". */
export function slugFromPath(path: string): string | null {
  const m = /^\/([a-z0-9][a-z0-9-]*)\/?$/.exec(path);
  return m ? m[1] : null;
}

export async function fetchData(path: string): Promise<PageData> {
  if (path === '/admin' || path.startsWith('/admin/')) {
    const res = await fetch('/api/me');
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    return { view: 'admin', me: await res.json() };
  }
  const slug = slugFromPath(path);
  const res = await fetch(slug ? `/api/locations/${slug}` : '/api/locations');
  if (res.status === 404) return { view: 'notfound' };
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  const body = await res.json();
  return slug ? { view: 'location', page: body } : { view: 'home', home: body };
}
