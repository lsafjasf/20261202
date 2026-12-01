package config

import (
	"strings"
)

// Resolver resolves a requested locale to one complete locale configuration.
// Fallback always selects a whole configuration; pieces from different
// locales are never merged.
type Resolver struct {
	store *Store
}

func NewResolver(store *Store) *Resolver {
	return &Resolver{store: store}
}

// Resolve performs BFS over fallback candidates starting from the requested
// locale and returns the first available whole configuration.
func (r *Resolver) Resolve(requested string) Resolution {
	result := Resolution{Requested: requested, Chain: []Hop{}}

	if !r.supported(requested) {
		result.Error = "locale not in supported list: " + requested
		return result
	}

	if cfg, ok := r.store.Config(requested); ok {
		result.DirectHit = true
		result.EffectiveLocale = requested
		result.Effective = cfg
		return result
	}

	visited := map[string]bool{requested: true}
	queue := []string{requested}

	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]

		candidates, conflict, detail := r.candidates(current)
		for _, candidate := range candidates {
			if visited[candidate] {
				continue
			}
			visited[candidate] = true

			hop := Hop{
				From:     current,
				To:       candidate,
				Reason:   r.hopReason(current, candidate, conflict),
				Conflict: conflict,
				Detail:   detail,
			}
			if conflict && !contains(result.Conflicts, detail) {
				result.Conflicts = append(result.Conflicts, detail)
			}
			result.Chain = append(result.Chain, hop)

			if cfg, ok := r.store.Config(candidate); ok {
				result.EffectiveLocale = candidate
				result.Effective = cfg
				return result
			}
			queue = append(queue, candidate)
		}
	}

	result.Error = "no available locale version reachable from " + requested
	return result
}

// ResolveAll resolves every supported locale. Missing versions never block
// other locales; each entry carries its own error if resolution fails.
func (r *Resolver) ResolveAll() map[string]Resolution {
	reg := r.store.Registry()
	out := make(map[string]Resolution, len(reg.SupportedLocales))
	for _, locale := range reg.SupportedLocales {
		out[locale] = r.Resolve(locale)
	}
	return out
}

// Statuses reports availability and static rule conflicts for the admin UI.
func (r *Resolver) Statuses() []LocaleStatus {
	reg := r.store.Registry()
	statuses := make([]LocaleStatus, 0, len(reg.SupportedLocales))
	for _, locale := range reg.SupportedLocales {
		status := LocaleStatus{Locale: locale}
		if cfg, ok := r.store.Config(locale); ok {
			status.Available = true
			status.Version = cfg.Version
		}
		if base, hasBase := reg.FallbackRules[locale]; hasBase {
			if custom, hasCustom := reg.CustomRules[locale]; hasCustom &&
				len(base) > 0 && len(custom) > 0 && base[0] != custom[0] {
				status.RuleConflict = true
				status.ConflictDetail = "fallbackRules=" + strings.Join(base, ">") +
					" 与 customRules=" + strings.Join(custom, ">") + " 冲突，改用区域优先级"
			}
		}
		statuses = append(statuses, status)
	}
	return statuses
}

// AffectedLocales returns all supported locales whose effective configuration
// comes from changedLocale: the locale itself plus every locale whose fallback
// chain reaches it.
func (r *Resolver) AffectedLocales(changedLocale string) []string {
	reg := r.store.Registry()
	affected := map[string]bool{}
	for _, locale := range reg.SupportedLocales {
		if locale == changedLocale {
			affected[locale] = true
			continue
		}
		resolution := r.Resolve(locale)
		if resolution.EffectiveLocale == changedLocale {
			affected[locale] = true
		}
	}
	out := make([]string, 0, len(affected))
	for locale := range affected {
		out = append(out, locale)
	}
	r.sortByPriority(out)
	return out
}

// candidates returns the ordered fallback candidate list for one missing
// locale. When the two rule sources disagree, the conflict is flagged and the
// regional priority order decides.
func (r *Resolver) candidates(locale string) ([]string, bool, string) {
	reg := r.store.Registry()
	base := dedupe(reg.FallbackRules[locale])
	custom := dedupe(reg.CustomRules[locale])

	conflict := false
	detail := ""
	var ordered []string

	switch {
	case len(base) > 0 && len(custom) > 0 && base[0] != custom[0]:
		conflict = true
		detail = locale + " 的回退规则冲突：fallbackRules=" + strings.Join(base, ">") +
			"，customRules=" + strings.Join(custom, ">") + "；按区域优先级裁决"
		ordered = r.mergeByPriority(base, custom)
	case len(custom) > 0:
		ordered = custom
	default:
		ordered = base
	}

	ordered = r.filterSupported(ordered)

	// Fall back to the whole regional priority list when rules are absent or
	// filtered out, then ensure the global default is always reachable.
	if len(ordered) == 0 {
		ordered = r.filterSupported(reg.RegionalPriority)
	}
	if !contains(ordered, reg.DefaultLocale) {
		ordered = append(ordered, reg.DefaultLocale)
	}

	ordered = remove(ordered, locale)
	return dedupe(ordered), conflict, detail
}

func (r *Resolver) mergeByPriority(lists ...[]string) []string {
	reg := r.store.Registry()
	rank := map[string]int{}
	for index, locale := range reg.RegionalPriority {
		rank[locale] = index
	}
	seen := map[string]bool{}
	merged := []string{}
	for _, list := range lists {
		for _, locale := range list {
			if !seen[locale] {
				seen[locale] = true
				merged = append(merged, locale)
			}
		}
	}
	sortStableByRank(merged, rank)
	return merged
}

func (r *Resolver) filterSupported(locales []string) []string {
	out := make([]string, 0, len(locales))
	for _, locale := range locales {
		if r.supported(locale) {
			out = append(out, locale)
		}
	}
	return out
}

func (r *Resolver) supported(locale string) bool {
	return contains(r.store.Registry().SupportedLocales, locale)
}

func (r *Resolver) hopReason(from, to string, conflict bool) string {
	reg := r.store.Registry()
	switch {
	case conflict:
		return "冲突裁决：按区域优先级选择"
	case to == reg.DefaultLocale:
		return "回退至全局默认语言"
	case language(from) == language(to):
		return "同语言区域回退"
	default:
		return "区域优先级回退"
	}
}

func (r *Resolver) sortByPriority(locales []string) {
	reg := r.store.Registry()
	rank := map[string]int{}
	for index, locale := range reg.RegionalPriority {
		rank[locale] = index
	}
	sortStableByRank(locales, rank)
}

func language(locale string) string {
	if index := strings.Index(locale, "-"); index > 0 {
		return locale[:index]
	}
	return locale
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func dedupe(list []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if !seen[item] {
			seen[item] = true
			out = append(out, item)
		}
	}
	return out
}

func remove(list []string, value string) []string {
	out := make([]string, 0, len(list))
	for _, item := range list {
		if item != value {
			out = append(out, item)
		}
	}
	return out
}
