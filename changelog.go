// Package arcmd embeds repository-level assets shared across internal packages.
package arcmd

import _ "embed"

// Changelog is the raw Markdown contents of the repository's CHANGELOG.md.
//
//go:embed CHANGELOG.md
var Changelog string
