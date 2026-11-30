// A small History API router for /admin.
export const route = $state({ path: location.pathname });

export function navigate(path: string) {
  if (path === route.path) return;
  history.pushState({}, '', path);
  route.path = path;
  window.scrollTo(0, 0);
}

addEventListener('popstate', () => {
  route.path = location.pathname;
});

/** Follows a same-origin /admin link without a page load. */
export function link(e: MouseEvent) {
  const a = (e.currentTarget as HTMLAnchorElement | null);
  if (!a || e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  const href = a.getAttribute('href') ?? '';
  if (!href.startsWith('/admin')) return;
  e.preventDefault();
  navigate(href);
}
