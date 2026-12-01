package quality

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
)

// HashString returns the hex SHA-256 of the joined parts. The unit
// separator avoids ambiguous concatenation.
func HashString(parts ...string) string {
	h := sha256.Sum256([]byte(strings.Join(parts, "\x1f")))
	return hex.EncodeToString(h[:])
}

// ShortHash returns the first 12 hex chars of HashString.
func ShortHash(parts ...string) string {
	return HashString(parts...)[:12]
}

// NewID generates a prefixed random stable identifier.
func NewID(prefix string) string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return prefix + "_" + strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return prefix + "_" + hex.EncodeToString(b)
}

// NewRunID generates a run record identifier.
func NewRunID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return "run_" + strconv.FormatInt(time.Now().UnixNano(), 36) + "_" + hex.EncodeToString(b)
}

// IssueKey builds the stable identity of a finding. It deliberately uses
// the stable field ID and positional row ID — never the CSV column name or
// column index — so column renames and type migrations keep ignore state.
func IssueKey(datasetID, ruleID, fieldID, rowID, discriminator string) string {
	return "iss_" + ShortHash(datasetID, ruleID, fieldID, rowID, discriminator)
}

// RuleIDForField returns the deterministic rule ID for a per-field rule.
func RuleIDForField(kind, fieldID string) string {
	return "rule_" + kind + "_" + fieldID
}
