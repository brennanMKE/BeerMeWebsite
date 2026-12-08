// Mirrors internal/api/views.go.

export interface Image {
  thumb: string;
  card: string;
  banner: string;
  alt: string;
}

export interface Venue {
  name: string;
  address: string;
  yelp?: string;
  map?: string;
}

export interface Event {
  id: string;
  title: string;
  status: 'published' | 'cancelled';
  startsAt: string;
  endsAt: string;
  when: string;
  date: string;
  timeRange: string;
  venue?: Venue;
  banner?: Image;
  photo?: Image;
  ics: string;
  luma?: string;
  notes?: string;
}

export interface Location {
  slug: string;
  name: string;
  city: string;
  description: string;
  timeZone: string;
  url: string;
  bluesky?: string;
  mastodon?: string;
  profile?: Image;
  banner?: Image;
  feeds: { ical: string; webcal: string; rss: string; atom: string };
}

export interface LocationPage {
  location: Location;
  featured: Event | null;
  next: Event | null;
  upcoming: Event[];
  past: Event[];
}

export interface Tile {
  slug: string;
  name: string;
  city: string;
  url: string;
  image?: Image;
  profile?: Image;
}

export interface Home {
  locations: Tile[];
}

// Mirrors internal/auth.MeView.
export interface Organizer {
  id: string;
  displayName: string;
  isAdmin: boolean;
}

export interface Me {
  signInEnabled: boolean;
  signInReady: boolean;
  signedIn: boolean;
  name?: string;
  avatar?: string;
  organizer: Organizer | null;
  accountsUrl?: string;
}

// Mirrors internal/auth.JoinView: the join page for an organizer invite.
export interface JoinView {
  state: 'invalid' | 'signin' | 'ready' | 'already' | 'taken' | 'unavailable';
  invite?: { inviter: string; note?: string; isAdmin: boolean };
  name?: string;
  signInEnabled: boolean;
}

export type PageData =
  | { view: 'home'; home: Home }
  | { view: 'location'; page: LocationPage }
  | { view: 'admin'; me: Me }
  | { view: 'join'; join: JoinView }
  | { view: 'notfound' };
