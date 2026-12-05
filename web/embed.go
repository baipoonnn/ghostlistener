// Package web holds the built dashboard, embedded into the Go binary.
package web

import "embed"

// Build is the dashboard built by `npm --prefix web run build`, under "build".
//
//go:embed all:build
var Build embed.FS
