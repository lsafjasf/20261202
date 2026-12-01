package config

import "sort"

// sortStableByRank orders locales by their regional-priority index. Locales
// missing from the rank map sink to the end, keeping their relative order.
func sortStableByRank(locales []string, rank map[string]int) {
	sort.SliceStable(locales, func(i, j int) bool {
		left, leftOK := rank[locales[i]]
		right, rightOK := rank[locales[j]]
		switch {
		case leftOK && rightOK:
			return left < right
		case leftOK:
			return true
		case rightOK:
			return false
		default:
			return false
		}
	})
}
