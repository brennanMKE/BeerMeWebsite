package apiv1

import (
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/brennanMKE/BeerMeWebsite/internal/apierr"
)

const openAPIDescription = "The Beer Beer Beer Me API: locations (SF Beer is \"sf\") and their monthly events. " +
	"Operations outside /api/v1/admin/ are public, read-only, need no key, allow any origin and are rate-limited per IP. " +
	"/api/v1/admin/ operations need an API key (`Authorization: Bearer bm_…`, made at /admin/keys) whose scopes allow them, or the admin site's browser session. " +
	"Times are in the location's time zone (America/Los_Angeles for sf): dates YYYY-MM-DD, times HH:MM, instants RFC 3339 with an offset. " +
	"Lists take limit (1-200, default 20) and cursor, and return {\"items\":[…],\"nextCursor\":…}. " +
	"Every error is {\"error\":{\"code\",\"message\",\"fields\"}}; the message says how to fix the call. " +
	"The same operations are MCP tools: public ones at /mcp, admin ones at /admin/mcp."

// BuildOpenAPI renders reg as an OpenAPI 3.1 document, deterministically.
func BuildOpenAPI(reg *Registry, baseURL string, extra []Route) ([]byte, error) {
	errSchema, err := jsonschema.ForType(reflect.TypeFor[apierr.Body](), schemaOptions())
	if err != nil {
		return nil, err
	}
	errRef := func(desc string) map[string]any {
		return map[string]any{"description": desc, "content": map[string]any{
			"application/json": map[string]any{"schema": map[string]any{"$ref": "#/components/schemas/Error"}}}}
	}
	paths := map[string]any{
		OpenAPIPath: map[string]any{"get": map[string]any{
			"operationId": "openapi", "summary": "This document.", "security": []any{},
			"responses": map[string]any{"200": map[string]any{"description": "the OpenAPI document"}},
		}},
	}
	item := func(p string) map[string]any {
		m, _ := paths[p].(map[string]any)
		if m == nil {
			m = map[string]any{}
			paths[p] = m
		}
		return m
	}
	for _, op := range reg.Operations() {
		var params []any
		formProps := map[string]any{}
		var formRequired []string
		for _, f := range op.fields {
			s := op.inSchema.Properties[f.jsonName]
			switch f.source {
			case fromPath, fromQuery:
				p := map[string]any{"name": f.param, "schema": s, "in": "query"}
				if f.source == fromPath {
					p["in"], p["required"] = "path", true
				}
				if s != nil && s.Description != "" {
					p["description"] = s.Description
				}
				params = append(params, p)
			case fromForm:
				formProps[f.param] = s
				if slices.Contains(op.inSchema.Required, f.jsonName) {
					formRequired = append(formRequired, f.param)
				}
			case fromFile:
				formProps[f.param] = map[string]any{"type": "string", "format": "binary", "description": "the image: JPEG, PNG, GIF or WebP, at most 15 MB"}
				formRequired = append(formRequired, f.param)
			}
		}
		status := op.Status
		if status == 0 {
			status = http.StatusOK
		}
		responses := map[string]any{
			strconv.Itoa(status): map[string]any{"description": "success", "content": map[string]any{
				"application/json": map[string]any{"schema": op.outSchema}}},
			"400": errRef("validation: fields names each field at fault"),
			"429": errRef("rate_limited: wait Retry-After seconds"),
			"500": errRef("internal"),
		}
		if strings.Contains(op.Path, "{") {
			responses["404"] = errRef("not_found")
		}
		mcp := "none"
		switch {
		case op.OnPublicMCP() && op.OnAdminMCP():
			mcp = "both"
		case op.OnPublicMCP():
			mcp = "public"
		case op.OnAdminMCP():
			mcp = "admin"
		}
		entry := map[string]any{
			"operationId":      op.Name,
			"summary":          op.Summary,
			"description":      op.Describe(),
			"x-required-scope": op.RequiredScope(),
			"x-mcp":            mcp,
			"responses":        responses,
		}
		if op.NoMCP != "" {
			entry["x-mcp-excluded"] = op.NoMCP
		}
		switch op.Access {
		case Public:
			entry["security"] = []any{}
		case SessionOnly:
			entry["security"] = []any{map[string]any{"session": []any{}}}
		default:
			entry["security"] = []any{map[string]any{"bearer": []any{}}, map[string]any{"session": []any{}}}
		}
		if op.Access != Public {
			responses["401"] = errRef("unauthorized: no valid API key or session")
			responses["403"] = errRef("forbidden: the key lacks the scope, or the session request is cross-site")
		}
		if len(params) > 0 {
			entry["parameters"] = params
		}
		switch {
		case op.Multipart:
			entry["requestBody"] = map[string]any{"required": true, "content": map[string]any{
				"multipart/form-data": map[string]any{"schema": map[string]any{
					"type": "object", "properties": formProps, "required": formRequired}}}}
			responses["413"] = errRef("too_large: over 15 MB")
			responses["415"] = errRef("validation: not multipart/form-data")
		case op.Method == http.MethodPost || op.Method == http.MethodPatch:
			body := op.inSchema.CloneSchemas()
			for _, f := range op.fields {
				if f.source != fromBody {
					delete(body.Properties, f.jsonName)
					body.Required = slices.DeleteFunc(slices.Clone(body.Required), func(n string) bool { return n == f.jsonName })
				}
			}
			entry["requestBody"] = map[string]any{"required": true, "content": map[string]any{
				"application/json": map[string]any{"schema": body}}}
			responses["409"] = errRef("conflict: the data's state refuses the change")
			responses["413"] = errRef("too_large: the body is over 64 KB")
			responses["415"] = errRef("validation: the body is not application/json")
		}
		item(op.Path)[strings.ToLower(op.Method)] = entry
	}
	for _, x := range extra {
		item(x.Path)[strings.ToLower(x.Method)] = x.Doc
	}
	doc := map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":       "Beer Beer Beer Me API",
			"version":     reg.Version,
			"description": openAPIDescription,
		},
		"servers": []any{map[string]any{"url": strings.TrimRight(baseURL, "/")}},
		"paths":   paths,
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"bearer":  map[string]any{"type": "http", "scheme": "bearer", "description": "an API key, bm_…"},
				"session": map[string]any{"type": "apiKey", "in": "cookie", "name": "accounts_rp_session", "description": "the admin site's sign-in; state-changing calls must be same-origin"},
			},
			"schemas": map[string]any{"Error": errSchema},
		},
	}
	return json.MarshalIndent(doc, "", "  ")
}
