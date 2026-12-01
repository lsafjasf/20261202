package api

import "strconv"

// itoa is the package-local integer-to-string helper used in audit summaries.
func itoa(v int) string { return strconv.Itoa(v) }
