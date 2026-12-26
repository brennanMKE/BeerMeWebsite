package apiv1

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/brennanMKE/BeerMeWebsite/internal/apierr"
	"github.com/brennanMKE/BeerMeWebsite/internal/assets"
)

// MaxBodyBytes caps a JSON request body.
const MaxBodyBytes = 64 << 10

// MaxUploadBytes caps a multipart upload: the image limit plus room for
// the form's other fields.
const MaxUploadBytes = assets.MaxUpload + 1<<20

// Decode builds op's In from a whole JSON object, the MCP path: the same
// rules as a REST body, path fields required. Empty raw is {}.
func (op Operation) Decode(raw []byte) (any, error) {
	v := reflect.New(op.in)
	if e := decodeObject(op, raw, v.Interface()); e != nil {
		return nil, e
	}
	missing := map[string]string{}
	for _, f := range op.fields {
		if f.source == fromPath && v.Elem().FieldByIndex(f.index).IsZero() {
			missing[f.jsonName] = "is required"
		}
	}
	if len(missing) > 0 {
		return nil, apierr.Validation(missing)
	}
	return v.Elem().Interface(), nil
}

// bind builds op's In from a REST request: the body, then path and query.
func bind(op Operation, w http.ResponseWriter, r *http.Request) (any, *apierr.Error) {
	v := reflect.New(op.in)
	elem := v.Elem()
	if op.Multipart {
		if e := bindMultipart(op, w, r, elem); e != nil {
			return nil, e
		}
	} else if op.Method != http.MethodGet && op.Method != http.MethodDelete {
		body, e := readBody(w, r)
		if e != nil {
			return nil, e
		}
		if e := decodeObject(op, body, v.Interface()); e != nil {
			return nil, e
		}
		for _, f := range op.fields {
			if f.source != fromBody && !elem.FieldByIndex(f.index).IsZero() {
				return nil, apierr.Field(f.jsonName, "%s belongs in the URL, not the body.", f.jsonName)
			}
		}
	}
	bad := map[string]string{}
	q := r.URL.Query()
	for _, f := range op.fields {
		fv := elem.FieldByIndex(f.index)
		switch f.source {
		case fromPath:
			if msg := setString(fv, r.PathValue(f.param)); msg != "" {
				bad[f.jsonName] = msg
			}
		case fromQuery:
			if q.Has(f.param) {
				if msg := setString(fv, q.Get(f.param)); msg != "" {
					bad[f.jsonName] = msg
				}
			}
		}
	}
	for name := range q {
		if !slices.ContainsFunc(op.fields, func(f inField) bool { return f.source == fromQuery && f.param == name }) {
			bad[name] = "is not a parameter of " + op.Name + "; it takes " + paramList(op, fromQuery)
		}
	}
	if len(bad) > 0 {
		return nil, apierr.Validation(bad)
	}
	return elem.Interface(), nil
}

func paramList(op Operation, src source) string {
	var names []string
	for _, f := range op.fields {
		if f.source == src {
			names = append(names, f.param)
		}
	}
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

func readBody(w http.ResponseWriter, r *http.Request) ([]byte, *apierr.Error) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBodyBytes))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return nil, apierr.TooLarge("The request body is over 64 KB.")
		}
		return nil, apierr.Invalid("The request body could not be read.")
	}
	if len(bytes.TrimSpace(b)) > 0 {
		mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mt != "application/json" {
			return nil, &apierr.Error{Status: http.StatusUnsupportedMediaType, Code: apierr.CodeValidation,
				Message: "Send the body as JSON with Content-Type: application/json."}
		}
	}
	return b, nil
}

func bindMultipart(op Operation, w http.ResponseWriter, r *http.Request, elem reflect.Value) *apierr.Error {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" {
		return &apierr.Error{Status: http.StatusUnsupportedMediaType, Code: apierr.CodeValidation,
			Message: "Send the image as multipart/form-data, e.g. curl -F file=@banner.jpg -F alt='…'."}
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxUploadBytes)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return apierr.TooLarge("An image can be at most 15 MB.")
		}
		return apierr.Invalid("The multipart form could not be read.")
	}
	defer r.MultipartForm.RemoveAll()
	for _, f := range op.fields {
		fv := elem.FieldByIndex(f.index)
		switch f.source {
		case fromForm:
			if vs := r.MultipartForm.Value[f.param]; len(vs) > 0 {
				if msg := setString(fv, vs[0]); msg != "" {
					return apierr.Field(f.jsonName, "%s %s", f.jsonName, msg)
				}
			}
		case fromFile:
			fhs := r.MultipartForm.File[f.param]
			if len(fhs) != 1 {
				return apierr.Field(f.param, "Send exactly one file in the field %q.", f.param)
			}
			file, err := fhs[0].Open()
			if err != nil {
				return apierr.Invalid("The uploaded file could not be read.")
			}
			data, err := io.ReadAll(io.LimitReader(file, assets.MaxUpload+1))
			file.Close()
			if err != nil {
				return apierr.Invalid("The uploaded file could not be read.")
			}
			if len(data) > assets.MaxUpload {
				return apierr.TooLarge("An image can be at most 15 MB.")
			}
			fv.Set(reflect.ValueOf(File{Name: fhs[0].Filename, Data: data}))
		}
	}
	return nil
}

// decodeObject decodes one JSON object into ptr, refusing unknown fields
// (and saying which fields there are) and trailing data.
func decodeObject(op Operation, raw []byte, ptr any) *apierr.Error {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		raw = []byte("{}")
	}
	if raw[0] != '{' {
		return apierr.Invalid("The arguments must be one JSON object.")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(ptr); err != nil {
		return decodeError(op, reflect.TypeOf(ptr), err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return apierr.Invalid("The arguments must be exactly one JSON object.")
	}
	return nil
}

func decodeError(op Operation, input reflect.Type, err error) *apierr.Error {
	var typeErr *json.UnmarshalTypeError
	msg := err.Error()
	switch {
	case strings.HasPrefix(msg, `json: unknown field "`):
		name, uerr := strconv.Unquote(strings.TrimPrefix(msg, "json: unknown field "))
		if uerr != nil {
			name = "body"
		}
		return apierr.Field(name, "%s is not a field of %s. It takes: %s.", name, op.Name, fieldList(op))
	case errors.As(err, &typeErr):
		field := jsonPath(input, typeErr.Field)
		if field == "" {
			field = "body"
		}
		return apierr.Field(field, "%s must be %s.", field, kindPhrase(typeErr.Type))
	}
	return apierr.Invalid("The body is not valid JSON.")
}

// jsonPath drops the names of embedded structs from an UnmarshalTypeError's
// field path. Go 1.26 includes them ("EventInput.notes") and Go 1.27 does
// not; they are not in the JSON the caller sent.
func jsonPath(t reflect.Type, path string) string {
	var out []string
	for _, name := range strings.Split(path, ".") {
		for t != nil && (t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice) {
			t = t.Elem()
		}
		var next reflect.Type
		embedded := false
		if t != nil && t.Kind() == reflect.Struct {
			for _, f := range reflect.VisibleFields(t) {
				tag, _, _ := strings.Cut(f.Tag.Get("json"), ",")
				if f.Anonymous && tag == "" && f.Name == name {
					next, embedded = f.Type, true
					break
				}
				if tag == name || tag == "" && f.Name == name {
					next = f.Type
				}
			}
		}
		if !embedded {
			out = append(out, name)
		}
		t = next
	}
	return strings.Join(out, ".")
}

func fieldList(op Operation) string {
	var names []string
	for _, f := range op.fields {
		if f.source != fromFile {
			names = append(names, f.jsonName)
		}
	}
	if len(names) == 0 {
		return "no arguments"
	}
	return strings.Join(names, ", ")
}

func kindPhrase(t reflect.Type) string {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.String:
		return "a string"
	case reflect.Bool:
		return "true or false"
	case reflect.Int, reflect.Int64:
		return "a whole number"
	case reflect.Slice:
		return "an array"
	case reflect.Struct, reflect.Map:
		return "an object"
	}
	return "a " + t.Kind().String()
}

// setString converts a URL or form value into fv.
func setString(fv reflect.Value, s string) string {
	if fv.Kind() == reflect.Pointer {
		p := reflect.New(fv.Type().Elem())
		if msg := setString(p.Elem(), s); msg != "" {
			return msg
		}
		fv.Set(p)
		return ""
	}
	switch fv.Kind() {
	case reflect.String:
		fv.SetString(s)
	case reflect.Int:
		n, err := strconv.Atoi(s)
		if err != nil {
			return "must be a whole number"
		}
		fv.SetInt(int64(n))
	case reflect.Bool:
		b, err := strconv.ParseBool(s)
		if err != nil {
			return "must be true or false"
		}
		fv.SetBool(b)
	}
	return ""
}
