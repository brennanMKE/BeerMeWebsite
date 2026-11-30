// An organizer's own API keys (docs/api.md): list, create, revoke. These
// calls need the browser session; an API key can't manage keys.
import { call } from './adminApi';

export interface ApiKey {
  id: string;
  name: string;
  prefix: string;
  scopes: string[];
  createdAt: string;
  expiresAt: string;
  lastUsedAt: string | null;
  revokedAt: string | null;
  status: 'active' | 'expired' | 'revoked';
}

export interface NewKey {
  name: string;
  scopes?: string[];
  preset?: 'read-only' | 'all';
  expiresInDays?: number;
}

export interface Scope {
  id: string;
  label: string;
  adminOnly?: boolean;
}

/** Every scope, in the order the server lists them, with what it allows. */
export const scopes: Scope[] = [
  { id: 'events:read', label: 'Read events, drafts included' },
  { id: 'events:write', label: 'Create, edit, publish and cancel events' },
  { id: 'venues:read', label: 'Read venues' },
  { id: 'venues:write', label: 'Add and edit venues' },
  { id: 'images:read', label: 'Read images' },
  { id: 'images:write', label: 'Upload images' },
  { id: 'social:read', label: 'Read social posts and connection status' },
  { id: 'social:write', label: 'Edit, send and skip social posts; pause posting' },
  { id: 'audit:read', label: 'Read the audit log' },
  { id: 'organizers:admin', label: 'Invite and remove organizers', adminOnly: true },
];

/** The scopes a preset stands for, for this organizer. */
export function presetScopes(preset: 'read-only' | 'all', isAdmin: boolean): string[] {
  return scopes
    .filter((s) => (preset === 'read-only' ? s.id.endsWith(':read') : isAdmin || !s.adminOnly))
    .map((s) => s.id);
}

export const lifetimes = [
  { days: 30, label: '30 days' },
  { days: 90, label: '90 days' },
  { days: 365, label: '1 year' },
];

const day = (iso: string) =>
  new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', year: 'numeric' }).format(new Date(iso));

/** "Expires Feb 27, 2027", "Expired Jan 2, 2027" or "Revoked Dec 1, 2026". */
export function keyStatus(k: ApiKey): string {
  if (k.status === 'revoked' && k.revokedAt) return 'Revoked ' + day(k.revokedAt);
  if (k.status === 'expired') return 'Expired ' + day(k.expiresAt);
  return 'Expires ' + day(k.expiresAt);
}

export function lastUsed(k: ApiKey): string {
  return k.lastUsedAt ? 'Last used ' + day(k.lastUsedAt) : 'Never used';
}

export const keysApi = {
  list: async () => (await call<{ items: ApiKey[] }>('GET', '/api/v1/admin/keys')).items,
  create: (k: NewKey) => call<{ key: ApiKey; secret: string }>('POST', '/api/v1/admin/keys', k),
  revoke: (id: string) => call<ApiKey>('DELETE', `/api/v1/admin/keys/${encodeURIComponent(id)}`),
};
