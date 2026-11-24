package web

import "embed"

// Content embeds the static web assets (HTML, CSS, JS) into the compiled binary.
//
//go:embed index.html
var Content embed.FS
