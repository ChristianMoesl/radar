package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
)

// DecodeList implements the SBX top-level array contract. null and legacy envelopes
// are errors, not empty inventories: callers must not infer resource absence.
func DecodeList[T any](output string) ([]T, error) {
	data := bytes.TrimSpace([]byte(output))
	if len(data) == 0 || data[0] != '[' {
		return nil, fmt.Errorf("unexpected sbx list output: expected an array")
	}
	var raw []json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("unexpected sbx list output: %w", err)
	}
	for _, row := range raw {
		if trimmed := bytes.TrimSpace(row); len(trimmed) == 0 || trimmed[0] != '{' {
			return nil, fmt.Errorf("unexpected sbx list row: expected an object")
		}
		if !uniqueListRowMembers(row) {
			return nil, fmt.Errorf("unexpected sbx list row: ambiguous object members")
		}
	}
	var rows []T
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("unexpected sbx list output: %w", err)
	}
	return rows, nil
}

// Check each native row before any struct/map decoding can discard members.
// Go's JSON struct decoder matches names case-insensitively, including Unicode
// simple-fold aliases. Escapes are decoded by Token before comparison. Unknown
// unique fields remain supported; do not echo private keys or values on refusal.
// Values stay opaque here: the typed consumer validates its own field contract.
func uniqueListRowMembers(row json.RawMessage) bool {
	decoder := json.NewDecoder(bytes.NewReader(row))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return false
	}
	seen := map[string]bool{}
	for decoder.More() {
		token, err := decoder.Token()
		key, ok := token.(string)
		if err != nil || !ok {
			return false
		}
		// Use one representative of every simple-fold cycle, not lowercase:
		// long s and Kelvin sign also alias ASCII JSON struct field names.
		key = strings.Map(func(r rune) rune {
			first := r
			for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
				if next < first {
					first = next
				}
			}
			return first
		}, key)
		if seen[key] {
			return false
		}
		seen[key] = true
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return false
		}
	}
	end, err := decoder.Token()
	return err == nil && end == json.Delim('}')
}

// ValidateVersion enforces the minimum stable CLI version without an upper bound.
// Callers validate command response schemas separately.
func ValidateVersion(output string) error {
	var version struct {
		Client struct {
			Version string `json:"version"`
		} `json:"client"`
	}
	if err := json.Unmarshal([]byte(output), &version); err != nil {
		return fmt.Errorf("unexpected sbx version output: %w", err)
	}
	var major, minor, patch int
	if n, err := fmt.Sscanf(version.Client.Version, "v%d.%d.%d", &major, &minor, &patch); err != nil || n != 3 || major < 0 || minor < 0 || patch < 0 || (major == 0 && minor < 54) || version.Client.Version != fmt.Sprintf("v%d.%d.%d", major, minor, patch) {
		return fmt.Errorf("unsupported SBX version %q: Radar requires SBX 0.54.0 or newer", version.Client.Version)
	}
	return nil
}
