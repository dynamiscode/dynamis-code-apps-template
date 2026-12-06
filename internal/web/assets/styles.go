// Package assets embeds the application's browser assets.
package assets

import "embed"

// Files contains the assets served by the web app.
//
//go:embed app.css clients.css components.css tokens.css no-javascript.css
//go:embed alpine-components.js htmx.min.js js/alpine.min.js
//go:embed notes-editor.js notes-editor.css
//go:embed favicon.ico favicon.svg
var Files embed.FS
