package api

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
)

// Warnings returns the _warnings the API has sent to this client, in the order
// they first appeared. Low-balance warnings are kept once per code, because
// their text changes with the balance. Other warnings are kept once per text.
func (c *Client) Warnings() []string {
	return c.warnings
}

// noteWarnings records the _warnings found at any depth of a response body.
func (c *Client) noteWarnings(body []byte) {
	// Most responses have no warnings, and batch responses are large.
	if !bytes.Contains(body, []byte(`"_warnings"`)) {
		return
	}
	var value any
	if err := json.Unmarshal(body, &value); err == nil {
		c.collectWarnings(value)
	}
}

func (c *Client) collectWarnings(value any) {
	switch typed := value.(type) {
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		// "_warnings" sorts before the lowercase keys, so the warnings of an
		// outer level come before those nested inside it.
		slices.Sort(keys)
		for _, key := range keys {
			if key != "_warnings" {
				c.collectWarnings(typed[key])
				continue
			}
			warnings, _ := typed[key].([]any)
			for _, warning := range warnings {
				if text, ok := warning.(string); ok {
					c.addWarning(text)
				}
			}
		}
	case []any:
		for _, item := range typed {
			c.collectWarnings(item)
		}
	}
}

func (c *Client) addWarning(warning string) {
	if !slices.ContainsFunc(c.warnings, func(seen string) bool {
		return warningKey(seen) == warningKey(warning)
	}) {
		c.warnings = append(c.warnings, warning)
	}
}

// warningKey identifies a warning for deduplication.
func warningKey(warning string) string {
	code, _, _ := strings.Cut(warning, ":")
	switch code {
	case "free_tier_low", "credits_low", "usage_limit_low":
		return code
	}
	return warning
}
