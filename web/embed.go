// Package web embeds the no-framework frontend assets and the sample CSV.
package web

import (
	"embed"
	"io/fs"
)

//go:embed index.html styles.css app.js sample.csv
var assets embed.FS

// Files returns the embedded asset filesystem rooted at the web directory.
func Files() fs.FS { return assets }

// SampleCSV is the bundled demo spreadsheet.
func SampleCSV() string {
	b, err := assets.ReadFile("sample.csv")
	if err != nil {
		panic(err)
	}
	return string(b)
}
