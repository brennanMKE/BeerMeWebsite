// Organizers and their invite links (docs/invites.md). Invites are made
// and revoked from the browser session only, by an admin. Nothing here
// carries an email address.
import { call } from './adminApi';

export interface OrganizerRow {
  id: string;
  name: string;
  isAdmin: boolean;
  status: 'active' | 'invited' | 'disabled';
  createdAt: string;
  lastSignInAt: string | null;
}

export interface Invite {
  id: string;
  note: string;
  isAdmin: boolean;
  createdBy: string;
  createdAt: string;
  expiresAt: string;
  status: 'open' | 'used' | 'revoked' | 'expired';
  usedBy?: string;
  usedAt?: string;
}

export interface NewInvite {
  note?: string;
  isAdmin?: boolean;
  days?: number;
}

interface List<T> {
  items: T[];
}

export const organizersApi = {
  list: () => call<List<OrganizerRow>>('GET', '/api/v1/admin/organizers').then((p) => p.items),
  remove: (id: string) => call<{ id: string; result: string }>('DELETE', `/api/v1/admin/organizers/${encodeURIComponent(id)}`),
  invites: () => call<List<Invite>>('GET', '/api/v1/admin/invites').then((p) => p.items),
  invite: (body: NewInvite) => call<{ invite: Invite; url: string }>('POST', '/api/v1/admin/invites', body),
  revoke: (id: string) => call<Invite>('DELETE', `/api/v1/admin/invites/${encodeURIComponent(id)}`),
};

const day = (iso: string) => new Date(iso).toLocaleDateString(undefined, { month: 'short', day: 'numeric', year: 'numeric' });

/** One line on where an invite stands. */
export function inviteStatus(i: Invite): string {
  switch (i.status) {
    case 'used':
      return `Used by ${i.usedBy ?? 'an organizer'}${i.usedAt ? ' on ' + day(i.usedAt) : ''}`;
    case 'revoked':
      return 'Revoked';
    case 'expired':
      return `Expired ${day(i.expiresAt)}`;
    default:
      return `Open until ${day(i.expiresAt)}`;
  }
}

/** When an organizer last signed in. */
export function lastSignIn(o: OrganizerRow): string {
  if (o.status === 'invited') return 'Email invitation, not taken up';
  return o.lastSignInAt ? `Last signed in ${day(o.lastSignInAt)}` : 'Never signed in';
}
