// A small History API router for /admin.
export const route = $state({ path: location.pathname });

// The editor's unsaved-changes guard: resolves true when it is fine to leave.
let leaveGuard: (() => Promise<boolean>) | null = null;

export function setLeaveGuard(guard: (() => Promise<boolean>) | null) {
  leaveGuard = guard;
}

/** Goes to an /admin path. `force` skips the unsaved-changes guard (after a save or a delete). */
export async function navigate(path: string, force = false) {
  if (path === route.path) return;
  if (!force && leaveGuard && !(await leaveGuard())) return;
  history.pushState({}, '', path);
  route.path = path;
  window.scrollTo(0, 0);
}

addEventListener('popstate', async () => {
  const target = location.pathname;
  if (target === route.path) return;
  if (leaveGuard) {
    // Back or forward with unsaved work: stay put until the organizer decides.
    history.pushState({}, '', route.path);
    if (!(await leaveGuard())) return;
    history.pushState({}, '', target);
  }
  route.path = target;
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
