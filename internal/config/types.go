package config

// Term maps a source term to the approved translation for a locale.
type Term struct {
	Key    string `json:"key"`
	Source string `json:"source"`
	Target string `json:"target"`
}

// RegionalFormats describes locale-specific formatting conventions.
type RegionalFormats struct {
	Date        string `json:"date"`
	Time        string `json:"time"`
	Currency    string `json:"currency"`
	NumberGroup string `json:"numberGroup"`
	DecimalMark string `json:"decimalMark"`
}

// LocaleConfig is the complete, self-contained prompt configuration for one
// locale version. Fallback always operates on a whole LocaleConfig; rules from
// different locales are never merged.
type LocaleConfig struct {
	Locale          string          `json:"locale"`
	Version         int             `json:"version"`
	UpdatedAt       string          `json:"updatedAt"`
	SystemPrompt    string          `json:"systemPrompt"`
	Template        string          `json:"template"`
	Terminology     []Term          `json:"terminology"`
	RegionalFormats RegionalFormats `json:"regionalFormats"`
	Forbidden       []string        `json:"forbidden"`
	Notes           string          `json:"notes"`
}

// Registry holds supported locales, regional priority and fallback rules.
type Registry struct {
	DefaultLocale    string              `json:"defaultLocale"`
	RegionalPriority []string            `json:"regionalPriority"`
	SupportedLocales []string            `json:"supportedLocales"`
	FallbackRules    map[string][]string `json:"fallbackRules"`
	// CustomRules represents an alternative rule source. When it disagrees with
	// FallbackRules for the same locale, the two rules conflict and resolution
	// falls back to regional priority.
	CustomRules map[string][]string `json:"customRules"`
}

// Hop records one fallback decision in the resolution chain.
type Hop struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Reason   string `json:"reason"`
	Conflict bool   `json:"conflict,omitempty"`
	Detail   string `json:"detail,omitempty"`
}

// Resolution is the result of resolving a requested locale.
type Resolution struct {
	Requested       string        `json:"requested"`
	Effective       *LocaleConfig `json:"effective"`
	EffectiveLocale string        `json:"effectiveLocale"`
	DirectHit       bool          `json:"directHit"`
	Chain           []Hop         `json:"chain"`
	Conflicts       []string      `json:"conflicts"`
	Error           string        `json:"error,omitempty"`
}

// LocaleStatus summarizes availability and rule conflicts per locale.
type LocaleStatus struct {
	Locale         string `json:"locale"`
	Available      bool   `json:"available"`
	RuleConflict   bool   `json:"ruleConflict"`
	ConflictDetail string `json:"conflictDetail,omitempty"`
	Version        int    `json:"version,omitempty"`
}

// ChangeRecord marks which locales were affected by a configuration edit.
type ChangeRecord struct {
	ID              string   `json:"id"`
	ChangedAt       string   `json:"changedAt"`
	ChangedLocale   string   `json:"changedLocale"`
	Fields          []string `json:"fields"`
	NewVersion      int      `json:"newVersion"`
	AffectedLocales []string `json:"affectedLocales"`
	Direct          bool     `json:"direct"`
}
