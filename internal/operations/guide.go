package operations

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/brennanMKE/BeerMeWebsite/internal/apierr"
	"github.com/brennanMKE/BeerMeWebsite/internal/apiv1"
)

// guides are the deeper docs the guide tool returns on demand, so tool
// descriptions can stay one line.
var guides = map[string]string{
	"overview": `Beer Beer Beer Me runs a monthly social in each of its locations, one per city; SF Beer is location "sf". Each event is one night at one bar (a venue).
Public tools need no key: list_locations, get_location, list_events, get_event, next_event, list_venues. Admin tools (on /admin/mcp, with an API key) manage events, venues, images, social posts, organizers and the audit log; the key's scopes decide which tools you see. Call whoami to see them.
Lists return {"items":[…],"nextCursor":…}: pass nextCursor back as cursor until it is null. limit is 1-200 (default 20). Event lists give compact rows (id, title, status, date or startsAt, venue name) unless detail=true; get_* tools give everything.
Topics: overview, publishing, duplicate, times, images, feeds, social, keys, errors.`,

	"publishing": `An event starts as a draft. Drafts are private: never on the site, feeds, calendars, events.json or the public API, and their images are not served.
publish_event puts it on /{slug}/, the iCal, RSS and Atom feeds, events.json and the embeddable fragment at once; subscribed calendars pick it up on their next poll (often hours). It is PUBLIC: confirm with the person first.
Every change to an event (update_event, a status change, editing its venue) bumps its iCal SEQUENCE, so calendars replace their copy rather than adding a second.
cancel_event keeps a published event in every feed, marked cancelled (iCal STATUS:CANCELLED), so calendars learn it is off; reinstate_event undoes that. unpublish_event takes a published event back to a draft and off the site; calendars drop it. delete_draft removes a draft for good; anything that was ever published is cancelled or unpublished instead, never deleted.
Changing a published event's time or venue tells subscribers at once; check with the person first.`,

	"duplicate": `duplicate_event copies an event as a new draft for the next month: the same weekday in the same week of the month (the second Tuesday stays the second Tuesday), at the same local time and length, across daylight-saving changes. A fifth weekday that next month lacks becomes its last. The copy keeps the venue, title, images and notes, and drops the Luma link (that belongs to one night). The bar usually changes: follow with update_event (venueId or newVenue), then publish_event.`,

	"times": `Every date and time is in the location's time zone (get_location_settings or get_location gives it; sf is America/Los_Angeles). Send date as YYYY-MM-DD and start/end as HH:MM, 24-hour, local. An end at or before the start means the night runs past midnight (21:00 to 01:00). An event lasts at most 12 hours. Leave start and end out of create_event to use the location's defaults (sf: 18:00-20:00). Outputs give date/start/end in local time and startsAt as RFC 3339 with the offset.`,

	"images": `Images are JPEG, PNG, GIF or WebP, at most 15 MB, and need alt text: say what a person who can't see it should know ("The bar at Crafty Fox"). Each is stored once and served at thumb (480px), card (1200px) and banner (2400px) sizes, re-encoded with location and other private metadata stripped.
An event has a banner (the wide image at the top of the page) and a photo (the round profile picture and feed image); either falls back to the venue's photo. Set them with update_event bannerId/photoId, using ids from list_images; "" clears one.
Uploading over MCP: call create_image_upload {slug, alt} and run the curl command it returns, with the path to the local file. It answers with the new image's id. The ticket works once, for 10 minutes. The server never fetches an image from a URL; the file must come from your machine. Over REST, POST the file as multipart/form-data to /api/v1/admin/locations/{slug}/images with alt.`,

	"feeds": `Each location has, under https://www.beerbeerbeer.me/{slug}/: ical (subscribe with webcal://), rss, atom, events.json, and events (an HTML fragment for other sites to embed). get_location gives the exact URLs. Feeds list upcoming events soonest first, then past ones newest first. Each event also has its own .ics (get_event's ics) to add once to a calendar. Feeds are cached for five minutes.`,

	"keys": `Admin tools need an API key (bm_…), made by an organizer at /admin/keys and shown once. Scopes: events:read, events:write, venues:read, venues:write, images:read, images:write, social:read, social:write, audit:read, organizers:admin (admins only). A write scope includes its read. Presets: read-only (every :read) and all. A key expires (90 days by default), can be revoked at once, and stops working if its organizer is removed. The tool list is filtered by the key's scopes. Keys cannot make or revoke keys: that needs the browser session. The audit log records the key's name with each change.`,

	"social": `Each location can post to one Bluesky and one Mastodon account; an admin connects them in the browser (/admin/settings). Keys never see credentials: get_social_status shows which accounts are connected, the templates, and whether posting is paused or a dry run.
publish_event writes, per connected network, an announce post sent after a short grace period (default 2 minutes: unpublishing in that time drops it) and a reminder at 10:00 local on the day. cancel_event after the announcement went writes a cancelled post; before it, it just drops what is pending. unpublish_event drops pending posts. Editing a published event rewrites unsent posts nobody edited; a sent or hand-edited post is marked stale and never reposted.
list_social_posts {id: event id} shows each post's state (draft, scheduled, sending, sent, failed, cancelled), time, text and, once sent, its URL. update_social_post changes an unsent post's body (Bluesky 300 graphemes, Mastodon 500 characters, links count 23) or scheduledAt. send_social_post sends it now and is PUBLIC: confirm with the person first. skip_social_post drops it. A post is never sent twice. set_social_paused {paused: true} stops all sending at once; resuming needs an admin.`,

	"errors": `A failed call returns {"error":{"code","message","fields"}}. The message says how to fix the call; fields names each argument at fault.
validation: fix the named fields (unknown fields are refused and the message lists the ones the tool takes). not_found: the id or slug is wrong; the message names the list tool that gives ids. conflict: the event's status refuses the action (e.g. publishing a published event); read the message and check the status with get_event_admin. forbidden: the key lacks a scope (make another key) or the tool needs an admin. unauthorized: the key is unknown, revoked or expired. rate_limited: wait and retry. too_large: an image over 15 MB.`,
}

var topics = func() []string {
	var t []string
	for k := range guides {
		t = append(t, k)
	}
	slices.Sort(t)
	return t
}()

type guideIn struct {
	Topic string `json:"topic,omitempty" query:"topic" jsonschema:"overview (default), publishing, duplicate, times, images, feeds, social, keys or errors"`
}

type guideOut struct {
	Topic  string   `json:"topic"`
	Text   string   `json:"text"`
	Topics []string `json:"topics"`
}

func guideOp() apiv1.Operation {
	return apiv1.Define(apiv1.Operation{Name: "guide", Method: http.MethodGet, Path: "/api/v1/guide",
		Summary: "Read the docs on one topic before acting: publishing and feeds, the duplicate rule, time zones, images, social posts, keys, errors.",
		Access:  apiv1.Public, AdminMCP: true},
		func(_ context.Context, in guideIn) (guideOut, error) {
			t := strings.ToLower(strings.TrimSpace(in.Topic))
			if t == "" {
				t = "overview"
			}
			text, ok := guides[t]
			if !ok {
				return guideOut{}, apierr.Field("topic", "No topic %q. Topics: %s.", in.Topic, strings.Join(topics, ", "))
			}
			return guideOut{Topic: t, Text: text, Topics: topics}, nil
		})
}
