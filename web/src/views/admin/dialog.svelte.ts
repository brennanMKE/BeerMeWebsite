// One confirm dialog and one notice for the whole organizers' area.
import type { Ask } from '../../lib/adminEvents';

// ask() resolves true when the organizer confirms; ConfirmDialog.svelte
// shows the question.
export const dialog = $state<{ current: Ask | null }>({ current: null });
let resolve: ((ok: boolean) => void) | null = null;

export function ask(question: Ask): Promise<boolean> {
  resolve?.(false);
  dialog.current = question;
  return new Promise((r) => (resolve = r));
}

export function answer(ok: boolean) {
  dialog.current = null;
  resolve?.(ok);
  resolve = null;
}

// A message that outlives the screen that caused it ("Draft deleted." once
// back on the list). Notice.svelte shows it in a live region.
export const notice = $state({ text: '', id: 0 });

export function flash(text: string) {
  notice.text = text;
  notice.id++;
}
