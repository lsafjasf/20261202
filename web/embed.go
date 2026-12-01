// Package web embeds the framework-free HTML/JS/CSS frontend into the binary.
package web

import "embed"

//go:embed index.html styles.css app.js
var assets embed.FS

// Assets returns the embedded frontend filesystem (files at its root).
func Assets() embed.FS { return assets }
