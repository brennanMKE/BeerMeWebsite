package operations

import (
	"context"
	"net/http"

	"github.com/brennanMKE/BeerMeWebsite/internal/apikeys"
	"github.com/brennanMKE/BeerMeWebsite/internal/apiv1"
	"github.com/brennanMKE/BeerMeWebsite/internal/paging"
	"github.com/brennanMKE/BeerMeWebsite/internal/social"
)

type postIn struct {
	ID string `json:"id" path:"id" jsonschema:"social post id"`
}

type updatePostIn struct {
	ID string `json:"id" path:"id" jsonschema:"social post id"`
	social.PostPatch
}

type pausedIn struct {
	Paused bool `json:"paused" jsonschema:"true stops all sending; false resumes (admins only)"`
}

type settingsIn struct {
	Slug string `json:"slug" path:"slug" jsonschema:"location slug, e.g. sf"`
	social.SettingsInput
}

type networkIn struct {
	Slug    string `json:"slug" path:"slug" jsonschema:"location slug, e.g. sf"`
	Network string `json:"network" path:"network" jsonschema:"bluesky or mastodon"`
}

type connectIn struct {
	Slug    string `json:"slug" path:"slug" jsonschema:"location slug, e.g. sf"`
	Network string `json:"network" path:"network" jsonschema:"bluesky or mastodon"`
	social.ConnectionInput
}

// socialOps are the posts, the status and the pause switch for keys
// (social:read, social:write), and the connections and settings, which only
// an admin's browser session may change: credentials never go near a key.
func socialOps(s *social.Service) []apiv1.Operation {
	const get, post, patch, del = http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodDelete
	scoped := func(name, method, path, scope, summary string) apiv1.Operation {
		return apiv1.Operation{Name: name, Method: method, Path: path, Access: apiv1.Scoped, Scope: scope, Summary: summary}
	}
	session := func(name, method, path, summary string) apiv1.Operation {
		return apiv1.Operation{Name: name, Method: method, Path: path, Access: apiv1.SessionOnly, Summary: summary,
			SessionNote: "Social accounts and settings are changed by an admin at /admin/settings."}
	}
	return []apiv1.Operation{
		apiv1.Define(scoped("list_social_posts", get, "/api/v1/admin/events/{id}/social-posts", apikeys.SocialRead,
			"List an event's Bluesky and Mastodon posts (guide topic social)."),
			func(ctx context.Context, in adminEventIn) (paging.List[social.PostView], error) {
				ps, err := s.ListPosts(ctx, in.ID)
				return paging.NewList(ps, nil), err
			}),
		apiv1.Define(scoped("get_social_post", get, "/api/v1/admin/social-posts/{id}", apikeys.SocialRead,
			"Get one social post."),
			func(ctx context.Context, in postIn) (social.PostView, error) { return s.Post(ctx, in.ID) }),
		apiv1.Define(scoped("update_social_post", patch, "/api/v1/admin/social-posts/{id}", apikeys.SocialWrite,
			"Change an unsent post's text, or its time (which schedules a draft)."),
			func(ctx context.Context, in updatePostIn) (social.PostView, error) {
				return s.UpdatePost(ctx, in.ID, in.PostPatch)
			}),
		apiv1.Define(func() apiv1.Operation {
			o := scoped("send_social_post", post, "/api/v1/admin/social-posts/{id}/send", apikeys.SocialWrite, "Send an unsent post now.")
			o.PublicEffect = "posts to the location's Bluesky or Mastodon account within seconds"
			return o
		}(),
			func(ctx context.Context, in postIn) (social.PostView, error) { return s.SendPost(ctx, in.ID) }),
		apiv1.Define(scoped("skip_social_post", post, "/api/v1/admin/social-posts/{id}/skip", apikeys.SocialWrite,
			"Skip an unsent post; it will not go."),
			func(ctx context.Context, in postIn) (social.PostView, error) { return s.SkipPost(ctx, in.ID) }),
		apiv1.Define(scoped("get_social_status", get, "/api/v1/admin/locations/{slug}/social", apikeys.SocialRead,
			"A location's social accounts (no credentials) and templates; whether posting is paused or a dry run."),
			func(ctx context.Context, in slugIn) (social.StatusView, error) { return s.Status(ctx, in.Slug) }),
		apiv1.Define(scoped("set_social_paused", post, "/api/v1/admin/social/paused", apikeys.SocialWrite,
			"Pause or resume all social posting, every location."),
			func(ctx context.Context, in pausedIn) (social.StatusView, error) { return s.SetPaused(ctx, in.Paused) }),

		// ---- admins, browser session only
		apiv1.Define(session("update_social_settings", patch, "/api/v1/admin/locations/{slug}/social",
			"Change a location's post templates, hashtags, grace period and reminder time."),
			func(ctx context.Context, in settingsIn) (social.StatusView, error) {
				return s.UpdateSettings(ctx, in.Slug, in.SettingsInput)
			}),
		apiv1.Define(session("save_social_connection", post, "/api/v1/admin/locations/{slug}/social/{network}",
			"Connect a location's Bluesky (handle, app password) or Mastodon (instance, token) account, then test it."),
			func(ctx context.Context, in connectIn) (social.ConnectionView, error) {
				return s.SaveConnection(ctx, in.Slug, in.Network, in.ConnectionInput)
			}),
		apiv1.Define(session("test_social_connection", post, "/api/v1/admin/locations/{slug}/social/{network}/test",
			"Sign in with the saved credentials and show which account they are."),
			func(ctx context.Context, in networkIn) (social.ConnectionView, error) {
				return s.TestConnection(ctx, in.Slug, in.Network)
			}),
		apiv1.Define(func() apiv1.Operation {
			o := session("delete_social_connection", del, "/api/v1/admin/locations/{slug}/social/{network}",
				"Disconnect an account; posts waiting to go to it are cancelled.")
			o.Destructive = true
			return o
		}(),
			func(ctx context.Context, in networkIn) (social.ConnectionView, error) {
				return s.DeleteConnection(ctx, in.Slug, in.Network)
			}),
	}
}
