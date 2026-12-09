package webassets

import "embed"

// Files contains all templates and static assets shipped with the binary.
//
//go:embed templates static
var Files embed.FS
