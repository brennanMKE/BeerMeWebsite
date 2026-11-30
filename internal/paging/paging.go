// Package paging is the one way lists are paged in /api/v1 and MCP: a
// limit and an opaque cursor in, {"items":[...],"nextCursor":...} out.
package paging

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"

	"github.com/brennanMKE/BeerMeWebsite/internal/apierr"
)

// Sizes.
const (
	DefaultLimit = 20
	MaxLimit     = 200
)

// Page is embedded in a list operation's input.
type Page struct {
	Limit  int    `json:"limit,omitempty" query:"limit" jsonschema:"1-200, default 20"`
	Cursor string `json:"cursor,omitempty" query:"cursor" jsonschema:"nextCursor from the previous page"`
}

// Size is the page size: DefaultLimit when unset, an error outside 1..MaxLimit.
func (p Page) Size() (int, error) {
	switch {
	case p.Limit == 0:
		return DefaultLimit, nil
	case p.Limit < 1 || p.Limit > MaxLimit:
		return 0, apierr.Field("limit", "limit must be 1 to 200.")
	}
	return p.Limit, nil
}

// List is every list operation's output.
type List[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"nextCursor" jsonschema:"pass as cursor for the next page; null on the last"`
}

// NewList never has null items.
func NewList[T any](items []T, next *string) List[T] {
	if items == nil {
		items = []T{}
	}
	return List[T]{Items: items, NextCursor: next}
}

// Encode returns v as an opaque cursor: unpadded base64url of its JSON.
func Encode(v any) *string {
	b, err := json.Marshal(v)
	if err != nil {
		panic("paging: Encode: " + err.Error())
	}
	s := base64.RawURLEncoding.EncodeToString(b)
	return &s
}

// Decode reverses Encode into v. Anything this API did not issue is a
// validation error naming cursor.
func Decode(s string, v any) error {
	bad := BadCursor()
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || len(b) == 0 {
		return bad
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return bad
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return bad
	}
	return nil
}

// BadCursor is the error for a cursor this API did not issue.
func BadCursor() error {
	return apierr.Field("cursor", "That cursor was not issued by this list. Pass nextCursor from the previous page exactly, or leave it out to start over.")
}

// Slice pages an in-memory list by offset: items from the cursor's offset,
// at most size, and the cursor for the rest.
func Slice[T any](all []T, p Page) ([]T, *string, error) {
	size, err := p.Size()
	if err != nil {
		return nil, nil, err
	}
	var at struct {
		O int `json:"o"`
	}
	if p.Cursor != "" {
		if err := Decode(p.Cursor, &at); err != nil {
			return nil, nil, err
		}
		if at.O < 0 || at.O > len(all) {
			at.O = len(all)
		}
	}
	end := min(at.O+size, len(all))
	var next *string
	if end < len(all) {
		next = Encode(struct {
			O int `json:"o"`
		}{end})
	}
	return all[at.O:end], next, nil
}
