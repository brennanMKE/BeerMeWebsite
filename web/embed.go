// Package web embeds the built Svelte app (web/dist). Build it first with
// `make web`; without a build the server answers with a placeholder page.
package web

import "embed"

//go:embed all:dist
var Dist embed.FS
