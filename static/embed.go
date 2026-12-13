// Package static holds the embedded web assets (stylesheets and the page template).
package static

import "embed"

// CSS holds the stylesheets served under /static/.
//
//go:embed *.css
var CSS embed.FS

// Templates holds the HTML templates.
//
//go:embed index.tmpl
var Templates embed.FS
