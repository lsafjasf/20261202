// Package web embeds the native HTML/CSS/JS frontend into the server binary.
package web

import "embed"

//go:embed index.html styles.css app.js
var Files embed.FS
