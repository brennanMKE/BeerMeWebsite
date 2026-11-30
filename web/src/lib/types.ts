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

export interface Chapter {
  slug: string;
  name: string;
  location: string;
  description: string;
  timeZone: string;
  url: string;
  bluesky?: string;
  mastodon?: string;
  profile?: Image;
  banner?: Image;
  feeds: { ical: string; webcal: string; rss: string; atom: string };
}

export interface ChapterPage {
  chapter: Chapter;
  featured: Event | null;
  next: Event | null;
  upcoming: Event[];
  past: Event[];
}

export interface Tile {
  slug: string;
  name: string;
  location: string;
  url: string;
  image?: Image;
  profile?: Image;
}

export interface Home {
  chapters: Tile[];
}

// Mirrors internal/auth.MeView.
export interface Organizer {
  id: string;
  email: string;
  displayName: string;
  isAdmin: boolean;
}

export interface Me {
  signInEnabled: boolean;
  signInReady: boolean;
  signedIn: boolean;
  email?: string;
  name?: string;
  avatar?: string;
  organizer: Organizer | null;
  accountsUrl?: string;
}

export type PageData =
  | { view: 'home'; home: Home }
  | { view: 'chapter'; page: ChapterPage }
  | { view: 'admin'; me: Me }
  | { view: 'notfound' };
