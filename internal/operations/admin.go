package operations

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/brennanMKE/BeerMeWebsite/internal/admin"
	"github.com/brennanMKE/BeerMeWebsite/internal/apierr"
	"github.com/brennanMKE/BeerMeWebsite/internal/apikeys"
	"github.com/brennanMKE/BeerMeWebsite/internal/apiv1"
	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
	"github.com/brennanMKE/BeerMeWebsite/internal/paging"
)

// EventRow is an event in a list: compact (id, title, status, date, start,
// venueName) unless detail was asked for, then the whole EventView.
type EventRow struct {
	admin.EventView
	compact bool
}

// MarshalJSON writes the compact or the full row.
func (r EventRow) MarshalJSON() ([]byte, error) {
	if !r.compact {
		return json.Marshal(r.EventView)
	}
	venue := ""
	if r.Venue != nil {
		venue = r.Venue.Name
	}
	return json.Marshal(struct {
		ID        string `json:"id"`
		Title     string `json:"title"`
		Status    string `json:"status"`
		Date      string `json:"date"`
		Start     string `json:"start"`
		VenueName string `json:"venueName,omitempty"`
	}{r.ID, r.Title, r.Status, r.Date, r.Start, venue})
}

type whoami struct {
	Organizer auth.Organizer `json:"organizer"`
	Via       string         `json:"via"`
	KeyName   string         `json:"keyName,omitempty"`
	Scopes    []string       `json:"scopes"`
	ExpiresAt *time.Time     `json:"expiresAt,omitempty"`
}

type adminEventsIn struct {
	Slug   string `json:"slug" path:"slug" jsonschema:"location slug, e.g. sf"`
	Status string `json:"status,omitempty" query:"status" jsonschema:"draft, published or cancelled; default all"`
	When   string `json:"when,omitempty" query:"when" jsonschema:"upcoming (soonest first), past or all (default, newest first)"`
	Detail bool   `json:"detail,omitempty" query:"detail" jsonschema:"full events instead of compact rows"`
	paging.Page
}

type adminEventIn struct {
	ID string `json:"id" path:"id" jsonschema:"event id"`
}

type createEventIn struct {
	Slug string `json:"slug" path:"slug" jsonschema:"location slug, e.g. sf"`
	admin.EventInput
}

type updateEventIn struct {
	ID string `json:"id" path:"id" jsonschema:"event id"`
	admin.EventInput
}

type deleted struct {
	ID      string `json:"id"`
	Deleted bool   `json:"deleted"`
}

type createVenueIn struct {
	Slug string `json:"slug" path:"slug" jsonschema:"location slug, e.g. sf"`
	admin.VenueInput
}

type updateVenueIn struct {
	ID string `json:"id" path:"id" jsonschema:"venue id"`
	admin.VenuePatch
}

type imagesIn struct {
	Slug string `json:"slug" path:"slug" jsonschema:"location slug, e.g. sf"`
	paging.Page
}

type uploadIn struct {
	Slug string     `json:"slug" path:"slug" jsonschema:"location slug, e.g. sf"`
	Alt  string     `json:"alt" form:"alt" jsonschema:"alt text: what a person who can't see the image should know"`
	File apiv1.File `json:"-" form:"file"`
}

type ticketIn struct {
	Slug string `json:"slug" path:"slug" jsonschema:"location slug, e.g. sf"`
	Alt  string `json:"alt" jsonschema:"alt text: what a person who can't see the image should know"`
}

type ticketOut struct {
	UploadURL string    `json:"uploadUrl"`
	ExpiresAt time.Time `json:"expiresAt"`
	Curl      string    `json:"curl" jsonschema:"run it with the local image's path in place of IMAGE"`
	Note      string    `json:"note"`
}

type inviteIn struct {
	ID string `json:"id" path:"id" jsonschema:"invite id"`
}

type organizerIn struct {
	ID string `json:"id" path:"id" jsonschema:"organizer id"`
}

type auditIn struct {
	Detail bool `json:"detail,omitempty" query:"detail" jsonschema:"include each entry's before/after detail"`
	paging.Page
}

type newKeyIn struct {
	Name          string   `json:"name" jsonschema:"what the key is for, e.g. Claude Code on my laptop"`
	Scopes        []string `json:"scopes,omitempty"`
	Preset        string   `json:"preset,omitempty" jsonschema:"read-only or all, instead of scopes"`
	ExpiresInDays int      `json:"expiresInDays,omitempty" jsonschema:"1-365, default 90"`
}

type newKeyOut struct {
	Key    apikeys.Key `json:"key"`
	Secret string      `json:"secret" jsonschema:"the key itself; shown this once and never again"`
}

type keyIn struct {
	ID string `json:"id" path:"id" jsonschema:"key id"`
}

func principal(ctx context.Context) *auth.Principal {
	p, _ := auth.PrincipalFrom(ctx)
	return p
}

func rows(views []admin.EventView, detail bool) []EventRow {
	out := make([]EventRow, len(views))
	for i, v := range views {
		out[i] = EventRow{EventView: v, compact: !detail}
	}
	return out
}

func adminOps(a *admin.Service, keys *apikeys.Store, baseURL string) []apiv1.Operation {
	op := func(name, method, path, scope, summary string) apiv1.Operation {
		return apiv1.Operation{Name: name, Method: method, Path: path, Access: apiv1.Scoped, Scope: scope, Summary: summary}
	}
	with := func(o apiv1.Operation, f func(*apiv1.Operation)) apiv1.Operation { f(&o); return o }
	const (
		get, post, patch, del = http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodDelete
	)
	transition := func(name, action, summary, public string) apiv1.Operation {
		return apiv1.Define(with(op(name, post, "/api/v1/admin/events/{id}/"+action, apikeys.EventsWrite, summary),
			func(o *apiv1.Operation) { o.PublicEffect = public }),
			func(ctx context.Context, in adminEventIn) (admin.EventView, error) {
				return a.Transition(ctx, in.ID, action)
			})
	}
	return []apiv1.Operation{
		apiv1.Define(apiv1.Operation{Name: "whoami", Method: get, Path: "/api/v1/admin/me", Access: apiv1.AnyCaller,
			Summary: "Who this key belongs to, its scopes and expiry."},
			func(ctx context.Context, _ struct{}) (whoami, error) {
				p := principal(ctx)
				return whoami{Organizer: *p.Organizer, Via: p.Via, KeyName: p.KeyName, Scopes: p.Scopes, ExpiresAt: p.ExpiresAt}, nil
			}),
		apiv1.Define(op("get_location_settings", get, "/api/v1/admin/locations/{slug}", apikeys.EventsRead,
			"Get a location's time zone and default start and end times."),
			func(ctx context.Context, in slugIn) (admin.LocationView, error) { return a.Location(ctx, in.Slug) }),

		// ---- events
		apiv1.Define(op("list_events_admin", get, "/api/v1/admin/locations/{slug}/events", apikeys.EventsRead,
			"List a location's events, drafts included. Compact rows unless detail=true."),
			func(ctx context.Context, in adminEventsIn) (paging.List[EventRow], error) {
				vs, next, err := a.ListEvents(ctx, in.Slug, admin.EventFilter{Status: in.Status, When: in.When, Page: in.Page})
				return paging.NewList(rows(vs, in.Detail), next), err
			}),
		apiv1.Define(op("get_event_admin", get, "/api/v1/admin/events/{id}", apikeys.EventsRead,
			"Get one event in full, drafts included."),
			func(ctx context.Context, in adminEventIn) (admin.EventView, error) { return a.Event(ctx, in.ID) }),
		apiv1.Define(with(op("create_event", post, "/api/v1/admin/locations/{slug}/events", apikeys.EventsWrite,
			"Create a draft event: date and a venue (venueId or newVenue); times default to the location's."),
			func(o *apiv1.Operation) {
				o.Status = http.StatusCreated
				o.Description = "Private until publish_event."
			}),
			func(ctx context.Context, in createEventIn) (admin.EventView, error) {
				return a.CreateEvent(ctx, in.Slug, in.EventInput)
			}),
		apiv1.Define(with(op("update_event", patch, "/api/v1/admin/events/{id}", apikeys.EventsWrite,
			"Change an event; fields left out keep their values."),
			func(o *apiv1.Operation) {
				o.Description = "On a published event the change reaches the site and calendars at once."
			}),
			func(ctx context.Context, in updateEventIn) (admin.EventView, error) {
				return a.UpdateEvent(ctx, in.ID, in.EventInput)
			}),
		transition("publish_event", admin.Publish, "Publish a draft.", "puts it on the site, feeds and calendars, and queues its social posts"),
		transition("unpublish_event", admin.Unpublish, "Take a published event back to a draft.", "removes it from the site, feeds and calendars"),
		transition("cancel_event", admin.Cancel, "Cancel a published event; it stays listed as cancelled.", "marks it cancelled on the site, feeds and calendars"),
		transition("reinstate_event", admin.Reinstate, "Reinstate a cancelled event.", "puts it back on as scheduled"),
		apiv1.Define(with(op("duplicate_event", post, "/api/v1/admin/events/{id}/duplicate", apikeys.EventsWrite,
			"Copy an event as next month's draft (same weekday of the same week; guide topic duplicate)."),
			func(o *apiv1.Operation) { o.Status = http.StatusCreated }),
			func(ctx context.Context, in adminEventIn) (admin.EventView, error) { return a.Duplicate(ctx, in.ID) }),
		apiv1.Define(with(op("delete_draft", del, "/api/v1/admin/events/{id}", apikeys.EventsWrite,
			"Delete a draft. A published event is unpublished or cancelled instead."),
			func(o *apiv1.Operation) { o.Destructive = true }),
			func(ctx context.Context, in adminEventIn) (deleted, error) {
				return deleted{ID: in.ID, Deleted: true}, a.DeleteDraft(ctx, in.ID)
			}),

		// ---- venues
		apiv1.Define(op("list_venues_admin", get, "/api/v1/admin/locations/{slug}/venues", apikeys.VenuesRead,
			"List a location's venues with their ids."),
			func(ctx context.Context, in venuesIn) (paging.List[admin.VenueView], error) {
				vs, err := a.ListVenues(ctx, in.Slug)
				if err != nil {
					return paging.List[admin.VenueView]{}, err
				}
				items, next, err := paging.Slice(vs, in.Page)
				return paging.NewList(items, next), err
			}),
		apiv1.Define(with(op("create_venue", post, "/api/v1/admin/locations/{slug}/venues", apikeys.VenuesWrite,
			"Add a venue."), func(o *apiv1.Operation) { o.Status = http.StatusCreated }),
			func(ctx context.Context, in createVenueIn) (admin.VenueView, error) {
				return a.CreateVenue(ctx, in.Slug, in.VenueInput)
			}),
		apiv1.Define(with(op("update_venue", patch, "/api/v1/admin/venues/{id}", apikeys.VenuesWrite,
			"Change a venue; fields left out keep their values."),
			func(o *apiv1.Operation) { o.Description = "Its published events change on the site and in calendars." }),
			func(ctx context.Context, in updateVenueIn) (admin.VenueView, error) {
				return a.UpdateVenue(ctx, in.ID, in.VenuePatch)
			}),

		// ---- images
		apiv1.Define(op("list_images", get, "/api/v1/admin/locations/{slug}/images", apikeys.ImagesRead,
			"List a location's images, newest first."),
			func(ctx context.Context, in imagesIn) (paging.List[admin.ImageView], error) {
				vs, next, err := a.ListImages(ctx, in.Slug, in.Page)
				return paging.NewList(vs, next), err
			}),
		apiv1.Define(with(op("upload_image", post, "/api/v1/admin/locations/{slug}/images", apikeys.ImagesWrite,
			"Upload an image as multipart/form-data: file and alt."),
			func(o *apiv1.Operation) {
				o.Status, o.Multipart = http.StatusCreated, true
				o.Description = "JPEG, PNG, GIF or WebP, at most 15 MB."
				o.NoMCP = "a multipart file upload; MCP clients use create_image_upload and curl"
			}),
			func(ctx context.Context, in uploadIn) (admin.ImageView, error) {
				return a.UploadImage(ctx, admin.Upload{Slug: in.Slug, Filename: in.File.Name, Alt: in.Alt, Data: in.File.Data})
			}),
		apiv1.Define(with(op("create_image_upload", post, "/api/v1/admin/locations/{slug}/image-uploads", apikeys.ImagesWrite,
			"Get a one-time curl command to upload a local image file (guide topic images)."),
			func(o *apiv1.Operation) { o.Status = http.StatusCreated }),
			func(ctx context.Context, in ticketIn) (ticketOut, error) {
				c, err := a.Location(ctx, in.Slug)
				if err != nil {
					return ticketOut{}, err
				}
				if len(in.Alt) == 0 || len(in.Alt) > 300 {
					return ticketOut{}, apierr.Field("alt", "Give alt text of 1 to 300 characters: what a person who can't see the image should know.")
				}
				id, secret, exp, err := keys.CreateTicket(ctx, principal(ctx), c.ID, in.Alt)
				if err != nil {
					return ticketOut{}, err
				}
				u := baseURL + "/api/v1/admin/uploads/" + id
				return ticketOut{UploadURL: u, ExpiresAt: exp,
					Curl: "curl -sS -H 'Authorization: Bearer " + secret + "' -F file=@IMAGE " + u,
					Note: "Works once, for 10 minutes. Answers with the image; set it with update_event bannerId or photoId."}, nil
			}),

		// ---- organizers
		apiv1.Define(op("list_organizers", get, "/api/v1/admin/organizers", apikeys.OrganizersAdmin,
			"List organizers, by name."),
			func(ctx context.Context, _ struct{}) (paging.List[admin.OrganizerView], error) {
				os, err := a.ListOrganizers(ctx)
				return paging.NewList(os, nil), err
			}),
		// Invite links: anyone may list them with organizers:admin, but making
		// and revoking one hands people into /admin, so it stays with a
		// person in the browser (docs/invites.md).
		apiv1.Define(op("list_invites", get, "/api/v1/admin/invites", apikeys.OrganizersAdmin,
			"List organizer invite links: open ones and those from the last 90 days."),
			func(ctx context.Context, _ struct{}) (paging.List[admin.InviteView], error) {
				vs, err := a.ListInvites(ctx)
				return paging.NewList(vs, nil), err
			}),
		apiv1.Define(apiv1.Operation{Name: "create_invite", Method: post, Path: "/api/v1/admin/invites", Access: apiv1.SessionOnly,
			Status: http.StatusCreated, Summary: "Make a single-use organizer invite link; the link is shown once. Admins only."},
			func(ctx context.Context, in admin.NewInvite) (admin.CreatedInvite, error) {
				return a.CreateInvite(ctx, baseURL, in)
			}),
		apiv1.Define(apiv1.Operation{Name: "revoke_invite", Method: del, Path: "/api/v1/admin/invites/{id}", Access: apiv1.SessionOnly,
			Destructive: true, Summary: "Revoke an organizer invite link; it stops working at once. Admins only."},
			func(ctx context.Context, in inviteIn) (admin.InviteView, error) {
				return a.RevokeInvite(ctx, in.ID)
			}),
		apiv1.Define(with(op("remove_organizer", del, "/api/v1/admin/organizers/{id}", apikeys.OrganizersAdmin,
			"Remove an organizer: withdraws an invitation, or disables them and their API keys."),
			func(o *apiv1.Operation) { o.Destructive = true }),
			func(ctx context.Context, in organizerIn) (admin.RemoveResult, error) {
				return a.RemoveOrganizer(ctx, in.ID)
			}),

		// ---- audit
		apiv1.Define(op("list_audit_log", get, "/api/v1/admin/audit", apikeys.AuditRead,
			"Read the audit log, newest first: who changed what, and with which key."),
			func(ctx context.Context, in auditIn) (paging.List[admin.AuditEntry], error) {
				es, next, err := a.AuditLog(ctx, in.Page, in.Detail)
				return paging.NewList(es, next), err
			}),

		// ---- API keys: the organizer's own, from the browser session only
		apiv1.Define(apiv1.Operation{Name: "list_api_keys", Method: get, Path: "/api/v1/admin/keys", Access: apiv1.SessionOnly,
			Summary: "List your API keys."},
			func(ctx context.Context, _ struct{}) (paging.List[apikeys.Key], error) {
				ks, err := keys.List(ctx, principal(ctx).Organizer.ID)
				return paging.NewList(ks, nil), err
			}),
		apiv1.Define(apiv1.Operation{Name: "create_api_key", Method: post, Path: "/api/v1/admin/keys", Access: apiv1.SessionOnly,
			Status: http.StatusCreated, Summary: "Make an API key; the secret is shown once."},
			func(ctx context.Context, in newKeyIn) (newKeyOut, error) {
				k, secret, err := keys.Create(ctx, principal(ctx).Organizer, apikeys.NewKey{Name: in.Name, Scopes: in.Scopes,
					Preset: in.Preset, ExpiresInDays: in.ExpiresInDays})
				return newKeyOut{Key: k, Secret: secret}, err
			}),
		apiv1.Define(apiv1.Operation{Name: "revoke_api_key", Method: del, Path: "/api/v1/admin/keys/{id}", Access: apiv1.SessionOnly,
			Destructive: true, Summary: "Revoke one of your API keys; it stops working at once."},
			func(ctx context.Context, in keyIn) (apikeys.Key, error) {
				return keys.Revoke(ctx, principal(ctx).Organizer.ID, in.ID)
			}),
	}
}
