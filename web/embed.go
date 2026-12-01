// Package web embeds the native HTML/CSS/JavaScript frontend into the binary.
package web

import "embed"

// FS contains the single-page frontend assets.
//
//go:embed index.html styles.css app.js
var FS embed.FS
