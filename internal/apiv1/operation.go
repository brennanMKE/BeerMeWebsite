// Package apiv1 is the operation registry behind /api/v1, its OpenAPI
// document and both MCP servers (docs/api.md, docs/mcp.md).
//
// An Operation, built with Define, is one call: its name (the OpenAPI
// operationId and the MCP tool name), method and path, who may call it, its
// input and output types, and the function that runs it. The REST router
// (rest.go), the OpenAPI document (openapi.go) and the MCP servers
// (internal/mcpserver) are all generated from the one Registry, so they
// cannot drift apart. REST and MCP decode input by the same rules (bind.go),
// run it through Registry.Invoke, and answer failures with the one
// apierr envelope.
//
// This package is generic. The operations themselves are in
// internal/operations.
package apiv1

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
)

// Access is who may call an operation.
type Access int

const (
	// Public: anyone, no key. A GET under /api/v1/ outside /api/v1/admin/,
	// served with CORS * and the per-IP limit, and a tool on /mcp.
	Public Access = iota
	// Scoped: an organizer whose key (or browser session) holds Scope.
	Scoped
	// AnyCaller: any organizer, any key (whoami).
	AnyCaller
	// SessionOnly: an organizer's browser session, never a key, so a leaked
	// key cannot mint or revoke keys. Not an MCP tool.
	SessionOnly
)

func (a Access) String() string {
	return [...]string{"public", "scoped", "any", "session"}[a]
}

// Operation is one call. Fill the exported fields and pass it to Define.
type Operation struct {
	Name        string // snake_case: the operationId and the MCP tool name
	Method      string
	Path        string // a Go 1.22 pattern under /api/v1/
	Summary     string // one line, the start of every description
	Description string // optional: what a caller must know beyond the summary
	Access      Access
	Scope       string // for Scoped
	Status      int    // success status; 0 is 200
	Destructive bool   // cannot be undone
	// PublicEffect says what the public sees change right away, if anything.
	PublicEffect string
	// NoMCP is why an admin operation is not an MCP tool; "" means it is.
	NoMCP string
	// SessionNote is what a SessionOnly refusal tells an API key to do
	// instead; "" is the API keys screen.
	SessionNote string
	// AdminMCP also lists a Public operation on the admin MCP server.
	AdminMCP bool
	// Multipart takes multipart/form-data over REST (an upload). Its In
	// fields come from form:"x" tags; one File field holds the file.
	Multipart bool

	in, out             reflect.Type
	inSchema, outSchema *jsonschema.Schema
	fields              []inField
	call                func(ctx context.Context, in any) (any, error)
}

// File is an uploaded file in a Multipart operation's In.
type File struct {
	Name string
	Data []byte
}

type source int

const (
	fromBody source = iota
	fromPath
	fromQuery
	fromForm
	fromFile
)

type inField struct {
	index    []int
	jsonName string
	source   source
	param    string
	typ      reflect.Type
}

var (
	nameRE      = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	pathParamRE = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)\}`)
	timeType    = reflect.TypeFor[time.Time]()
	fileType    = reflect.TypeFor[File]()
	rawType     = reflect.TypeFor[json.RawMessage]()
)

func schemaOptions() *jsonschema.ForOptions {
	return &jsonschema.ForOptions{TypeSchemas: map[reflect.Type]*jsonschema.Schema{
		timeType: {Type: "string", Format: "date-time"},
		rawType:  {Description: "any JSON"},
	}}
}

// Define binds op to fn. In and Out must be structs; In's fields need a
// json tag each, and a path:"x", query:"x" or (Multipart) form:"x" tag for
// anything not in the JSON body. It panics on a wiring bug.
func Define[In, Out any](op Operation, fn func(ctx context.Context, in In) (Out, error)) Operation {
	inT, outT := reflect.TypeFor[In](), reflect.TypeFor[Out]()
	if inT.Kind() != reflect.Struct || outT.Kind() != reflect.Struct {
		panic(fmt.Sprintf("apiv1: %s: In and Out must be structs", op.Name))
	}
	op.in, op.out = inT, outT
	op.fields = inFields(op, inT)
	var tags, params []string
	for _, f := range op.fields {
		switch f.source {
		case fromBody:
			if op.Method == http.MethodGet || op.Method == http.MethodDelete || op.Multipart {
				panic(fmt.Sprintf("apiv1: %s: body field %q on a %s; give it a path, query or form tag", op.Name, f.jsonName, op.Method))
			}
		case fromPath:
			tags = append(tags, f.param)
		case fromForm, fromFile:
			if !op.Multipart {
				panic(fmt.Sprintf("apiv1: %s: form field %q on an operation that is not Multipart", op.Name, f.jsonName))
			}
		}
	}
	for _, m := range pathParamRE.FindAllStringSubmatch(op.Path, -1) {
		params = append(params, m[1])
	}
	slices.Sort(tags)
	slices.Sort(params)
	if !slices.Equal(tags, params) {
		panic(fmt.Sprintf("apiv1: %s: path tags %v do not match %s", op.Name, tags, op.Path))
	}
	var err error
	if op.inSchema, err = jsonschema.ForType(inT, schemaOptions()); err != nil {
		panic(fmt.Sprintf("apiv1: %s: input schema: %v", op.Name, err))
	}
	if op.outSchema, err = jsonschema.ForType(outT, schemaOptions()); err != nil {
		panic(fmt.Sprintf("apiv1: %s: output schema: %v", op.Name, err))
	}
	compact(op.inSchema)
	compact(op.outSchema)
	op.call = func(ctx context.Context, in any) (any, error) {
		v, ok := in.(In)
		if !ok {
			return nil, fmt.Errorf("apiv1: %s: called with %T", op.Name, in)
		}
		return fn(ctx, v)
	}
	return op
}

func inFields(op Operation, t reflect.Type) []inField {
	var out []inField
	for _, sf := range reflect.VisibleFields(t) {
		if sf.Anonymous || !sf.IsExported() {
			continue
		}
		tag := sf.Tag.Get("json")
		name, _, _ := strings.Cut(tag, ",")
		f := inField{index: sf.Index, jsonName: name, typ: sf.Type}
		p, hasPath := sf.Tag.Lookup("path")
		q, hasQuery := sf.Tag.Lookup("query")
		fm, hasForm := sf.Tag.Lookup("form")
		switch {
		case sf.Type == fileType:
			if !hasForm || name != "-" {
				panic(fmt.Sprintf("apiv1: %s: File field %s needs json:\"-\" and a form tag", op.Name, sf.Name))
			}
			f.source, f.param, f.jsonName = fromFile, fm, fm
		case name == "" || name == "-":
			panic(fmt.Sprintf("apiv1: %s: field %s needs a json tag", op.Name, sf.Name))
		case hasPath:
			f.source, f.param = fromPath, p
		case hasQuery:
			f.source, f.param = fromQuery, q
		case hasForm:
			f.source, f.param = fromForm, fm
		}
		if f.source == fromPath || f.source == fromQuery || f.source == fromForm {
			if !urlKindOK(sf.Type) {
				panic(fmt.Sprintf("apiv1: %s: URL field %s has unsupported type %s", op.Name, sf.Name, sf.Type))
			}
		}
		out = append(out, f)
	}
	return out
}

func urlKindOK(t reflect.Type) bool {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.String, reflect.Int, reflect.Bool:
		return true
	}
	return false
}

// compact makes a schema cheaper to send without changing what it
// accepts: an optional pointer's ["null", T] becomes T.
func compact(s *jsonschema.Schema) {
	if s == nil {
		return
	}
	if len(s.Types) == 2 && slices.Contains(s.Types, "null") {
		s.Type = s.Types[0]
		if s.Type == "null" {
			s.Type = s.Types[1]
		}
		s.Types = nil
	}
	for _, p := range s.Properties {
		compact(p)
	}
	compact(s.Items)
	compact(s.AdditionalProperties)
}

// InputSchema is the JSON schema of the whole In: an MCP tool's arguments.
func (op Operation) InputSchema() *jsonschema.Schema { return op.inSchema.CloneSchemas() }

// OutputSchema is the JSON schema of Out.
func (op Operation) OutputSchema() *jsonschema.Schema { return op.outSchema.CloneSchemas() }

// Defined reports whether op was built with Define.
func (op Operation) Defined() bool { return op.call != nil }

// OnPublicMCP reports whether op is a tool on /mcp.
func (op Operation) OnPublicMCP() bool { return op.Access == Public }

// OnAdminMCP reports whether op is a tool on /admin/mcp.
func (op Operation) OnAdminMCP() bool {
	switch op.Access {
	case Public:
		return op.AdminMCP
	case Scoped, AnyCaller:
		return op.NoMCP == "" && !op.Multipart
	}
	return false
}

// Describe is the one description OpenAPI and MCP both use: DESTRUCTIVE
// first when it applies, the summary and the detail.
func (op Operation) Describe() string {
	var b strings.Builder
	if op.Destructive {
		b.WriteString("DESTRUCTIVE: ")
	}
	if op.PublicEffect != "" {
		b.WriteString("PUBLIC: " + op.PublicEffect + ". ")
	}
	b.WriteString(op.Summary)
	if op.Description != "" {
		b.WriteString(" " + op.Description)
	}
	return b.String()
}

// RequiredScope names what a caller needs, for documentation.
func (op Operation) RequiredScope() string {
	switch op.Access {
	case Public:
		return "none"
	case AnyCaller:
		return "any key"
	case SessionOnly:
		return "browser session"
	}
	return op.Scope
}

// Call runs op on in, a value Decode or the REST binder returned.
func (op Operation) Call(ctx context.Context, in any) (any, error) { return op.call(ctx, in) }
