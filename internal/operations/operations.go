// Package operations defines every /api/v1 operation, public and admin, in
// one registry (internal/apiv1). The REST routes, the OpenAPI document and
// both MCP servers are generated from it; the business rules live in
// internal/admin, internal/api and internal/apikeys, once.
package operations

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"

	"github.com/brennanMKE/BeerMeWebsite/internal/admin"
	"github.com/brennanMKE/BeerMeWebsite/internal/api"
	"github.com/brennanMKE/BeerMeWebsite/internal/apierr"
	"github.com/brennanMKE/BeerMeWebsite/internal/apikeys"
	"github.com/brennanMKE/BeerMeWebsite/internal/apiv1"
	"github.com/brennanMKE/BeerMeWebsite/internal/assets"
	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
	"github.com/brennanMKE/BeerMeWebsite/internal/social"
)

// Version is reported by the OpenAPI document and the MCP servers.
const Version = "1.0.0"

// Deps is what the operations run on.
type Deps struct {
	Site    *api.Site
	Admin   *admin.Service
	Keys    *apikeys.Store
	Social  *social.Service // posts and connections; required
	BaseURL string
	Log     *slog.Logger
}

// Build returns the registry with every operation, and the routes that are
// not operations (the upload-ticket endpoint).
func Build(d Deps, authFail *apiv1.Limiter) (*apiv1.Registry, []apiv1.Route) {
	reg := apiv1.NewRegistry(Version, d.Log)
	p := &public{site: d.Site}
	reg.Add(p.ops()...)
	reg.Add(guideOp())
	reg.Add(adminOps(d.Admin, d.Keys, d.BaseURL)...)
	reg.Add(socialOps(d.Social)...)
	return reg, []apiv1.Route{uploadRoute(reg, d, authFail)}
}

// uploadRoute is POST /api/v1/admin/uploads/{id}: the curl command
// create_image_upload hands out. The URL names the ticket; its secret is
// the bearer token. It stores the image through the same
// admin.Service.UploadImage as upload_image.
func uploadRoute(reg *apiv1.Registry, d Deps, authFail *apiv1.Limiter) apiv1.Route {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		ip := apiv1.ClientIP(r)
		if wait, ok := authFail.Peek("fail:" + ip); !ok {
			apiv1.WriteError(w, apierr.RateLimited(wait))
			return
		}
		secret, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		t, err := d.Keys.ClaimTicket(r.Context(), r.PathValue("id"), strings.TrimSpace(secret))
		if errors.Is(err, apikeys.ErrTicket) {
			authFail.Allow("fail:" + ip)
			apiv1.WriteError(w, apierr.Unauthorized("That upload ticket is unknown, used or expired. Call create_image_upload for a new one."))
			return
		}
		if err != nil {
			apiv1.WriteError(w, apierr.As(d.Log, "upload ticket", err))
			return
		}
		ctx := auth.WithPrincipal(r.Context(), t.Principal)
		f, e := readFile(w, r)
		if e == nil {
			var v admin.ImageView
			v, err = d.Admin.UploadImage(ctx, admin.Upload{LocationID: t.LocationID, Filename: f.Name, Alt: t.AltText, Data: f.Data})
			if err == nil {
				if err := d.Keys.FinishTicket(ctx, t.ID, v.ID); err != nil {
					d.Log.Error("upload ticket finish", "err", err)
				}
				reg.Invalidate()
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusCreated)
				writeJSON(w, v)
				return
			}
			e = apierr.As(d.Log, "upload ticket", err)
		}
		if err := d.Keys.ReleaseTicket(ctx, t.ID); err != nil {
			d.Log.Error("upload ticket release", "err", err)
		}
		apiv1.WriteError(w, e)
	})
	return apiv1.Route{Method: http.MethodPost, Path: "/api/v1/admin/uploads/{id}", Handler: h, Doc: map[string]any{
		"operationId": "upload_with_ticket",
		"summary":     "Upload the image a create_image_upload ticket is for.",
		"description": "multipart/form-data with one field, file. Authorization: Bearer bmu_… (the ticket's secret). Single use, 10 minutes. Not an MCP tool: the curl command create_image_upload returns calls it.",
		"security":    []any{},
		"x-mcp":       "none",
		"parameters":  []any{map[string]any{"name": "id", "in": "path", "required": true, "schema": map[string]any{"type": "string"}}},
		"responses": map[string]any{
			"201": map[string]any{"description": "the stored image"},
			"401": map[string]any{"description": "the ticket is unknown, used or expired"},
			"413": map[string]any{"description": "over 15 MB"},
		},
	}}
}

func writeJSON(w io.Writer, v any) { json.NewEncoder(w).Encode(v) }

// readFile reads the one "file" field of a multipart upload.
func readFile(w http.ResponseWriter, r *http.Request) (apiv1.File, *apierr.Error) {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" {
		return apiv1.File{}, &apierr.Error{Status: http.StatusUnsupportedMediaType, Code: apierr.CodeValidation,
			Message: "Send the image as multipart/form-data: curl -F file=@IMAGE …"}
	}
	r.Body = http.MaxBytesReader(w, r.Body, apiv1.MaxUploadBytes)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return apiv1.File{}, apierr.TooLarge("An image can be at most 15 MB.")
		}
		return apiv1.File{}, apierr.Invalid("The multipart form could not be read.")
	}
	defer r.MultipartForm.RemoveAll()
	fhs := r.MultipartForm.File["file"]
	if len(fhs) != 1 {
		return apiv1.File{}, apierr.Field("file", "Send exactly one file in the field \"file\".")
	}
	file, err := fhs[0].Open()
	if err != nil {
		return apiv1.File{}, apierr.Invalid("The uploaded file could not be read.")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, assets.MaxUpload+1))
	if err != nil {
		return apiv1.File{}, apierr.Invalid("The uploaded file could not be read.")
	}
	return apiv1.File{Name: fhs[0].Filename, Data: data}, nil
}
