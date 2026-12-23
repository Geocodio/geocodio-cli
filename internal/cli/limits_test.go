package cli

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// runAgainst runs the CLI against a server that always answers with status and
// body, and returns both output streams and the error.
func runAgainst(t *testing.T, status int, body string, args ...string) (stdout, stderr string, err error) {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	defer server.Close()

	stdout, stderr = captureOutput(t, func() {
		err = Run(context.Background(), append([]string{
			"geocodio", "--api-key", "test-api-key", "--base-url", server.URL,
		}, args...))
	})
	return stdout, stderr, err
}

func writeLines(t *testing.T, lines string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lines.txt")
	require.NoError(t, os.WriteFile(path, []byte(lines), 0o600))
	return path
}

func TestWarningsPrintOncePerRunOnStderr(t *testing.T) {
	// The two low-balance texts differ only after the code, and the ignored
	// field warning repeats at the batch item and result levels.
	body := `{
		"_warnings": ["credits_low: 90 credits left", "Ignored field \"foo\""],
		"results": [
			{"query": "a", "response": {
				"_warnings": ["credits_low: 89 credits left", "Ignored field \"foo\""],
				"results": [{"formatted_address": "A", "_warnings": ["Ignored field \"foo\"", "Partial match"]}]
			}},
			{"query": "b", "response": {"_warnings": ["Ignored field \"bar\""], "results": []}}
		]
	}`
	batchFile := writeLines(t, "a\nb\n")

	for _, mode := range []string{"", "--json", "--agent"} {
		t.Run("mode "+mode, func(t *testing.T) {
			args := []string{"geocode", "--batch", batchFile}
			if mode != "" {
				args = append([]string{mode}, args...)
			}
			stdout, stderr, err := runAgainst(t, http.StatusOK, body, args...)
			require.NoError(t, err)

			assert.Equal(t, "Warning: credits_low: 90 credits left\n"+
				"Warning: Ignored field \"foo\"\n"+
				"Warning: Partial match\n"+
				"Warning: Ignored field \"bar\"\n", stderr)

			if mode == "--json" {
				var parsed map[string]any
				require.NoError(t, json.Unmarshal([]byte(stdout), &parsed), "stdout must stay clean JSON")
				assert.Len(t, parsed["_warnings"], 2)
				assert.Contains(t, stdout, "89 credits left")
				assert.Contains(t, stdout, "Partial match")
			} else {
				assert.NotContains(t, stdout, "credits_low")
				assert.NotContains(t, stdout, "Partial match")
			}
		})
	}
}

func TestWarningsReachJSONOutput(t *testing.T) {
	const warning = `"_warnings":["usage_limit_low: close to the limit"]`

	tests := []struct {
		name string
		body string
		args []string
	}{
		{"batch reverse", `{` + warning + `,"results":[]}`, []string{"reverse", "--batch", writeLines(t, "38.9,-77.0\n")}},
		{"single", `{` + warning + `,"results":[]}`, []string{"geocode", "Washington DC"}},
		{"distance", `{` + warning + `,"destinations":[]}`, []string{"distance", "a", "b"}},
		{"distance matrix", `{` + warning + `,"results":[]}`, []string{"distance-matrix", "--origins", writeLines(t, "a\n"), "--destinations", writeLines(t, "b\n")}},
		{"distance job create", `{` + warning + `,"identifier":"abc","status":"ENQUEUED"}`, []string{"distance-jobs", "create", "--name", "n", "--origins", writeLines(t, "a\n"), "--destinations", writeLines(t, "b\n")}},
		{"distance job status", `{` + warning + `,"data":{"identifier":"abc","status":"COMPLETED"}}`, []string{"distance-jobs", "status", "abc"}},
		{"distance job list", `{` + warning + `,"data":[]}`, []string{"distance-jobs", "list"}},
		{"list status", `{` + warning + `,"id":42}`, []string{"lists", "status", "42"}},
		{"list upload", `{` + warning + `,"id":42}`, []string{"lists", "upload", "--direction", "forward", "--format", "{{A}}", writeLines(t, "a\n")}},
		{"list list", `{` + warning + `,"lists":[]}`, []string{"lists", "list"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, err := runAgainst(t, http.StatusOK, tt.body, append([]string{"--json"}, tt.args...)...)
			require.NoError(t, err)

			var parsed map[string]any
			require.NoError(t, json.Unmarshal([]byte(stdout), &parsed))
			assert.Equal(t, []any{"usage_limit_low: close to the limit"}, parsed["_warnings"])
			assert.Equal(t, 1, strings.Count(stderr, "Warning: usage_limit_low: close to the limit\n"), stderr)
		})
	}
}

func TestEmptyWarningsAreOmittedFromJSON(t *testing.T) {
	stdout, stderr, err := runAgainst(t, http.StatusOK, `{"_warnings":[],"results":[]}`, "--json", "geocode", "a")
	require.NoError(t, err)

	assert.NotContains(t, stdout, "_warnings")
	assert.Empty(t, stderr)
}

func TestBalanceBlocks(t *testing.T) {
	const actionURL = "https://dash.geocod.io/billing"
	const resetsAt = "2026-12-24T00:00:00+00:00"

	for _, code := range []string{"free_tier_exhausted", "credits_exhausted", "usage_limit_reached"} {
		for _, status := range []int{http.StatusForbidden, http.StatusPaymentRequired} {
			for _, resets := range []string{"", resetsAt} {
				name := code + " " + http.StatusText(status) + " " + resets
				t.Run(name, func(t *testing.T) {
					body := `{"error":"Out of balance.","code":"` + code + `","action_url":"` + actionURL + `"`
					want := "Out of balance.\n" + actionURL
					if resets != "" {
						body += `,"resets_at":"` + resets + `"`
						want += "\nResets at: " + resets
					}
					body += "}"

					for _, mode := range []string{"--json", "--agent", "--no-color"} {
						_, _, err := runAgainst(t, status, body, mode, "geocode", "a")
						require.Error(t, err)
						assert.True(t, strings.HasSuffix(err.Error(), ": "+want), err.Error())
						assert.Equal(t, 3, ExitCode(err), mode)
					}
				})
			}
		}
	}
}

func TestOtherFailuresExitOne(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"missing permission", http.StatusForbidden, `{"error":"Not allowed."}`, "geocodio API error (403): Not allowed."},
		{"unknown code", http.StatusForbidden, `{"error":"Nope.","code":"something_new","action_url":"https://example.com"}`, "geocodio API error (403): Nope."},
		{"object error", http.StatusUnprocessableEntity, `{"message":"The name field is required.","error":{"name":["The name field is required."]},"code":"validation_failed"}`, "geocodio API error (422): The name field is required."},
		{"HTML rate limit", http.StatusTooManyRequests, "<!DOCTYPE html>\n<html><body>Too Many Requests</body></html>", "geocodio API error (429): rate limit reached, wait a moment and try again"},
		{"HTML server error", http.StatusBadGateway, "<html><body>bad</body></html>", "geocodio API error (502): Bad Gateway"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := runAgainst(t, tt.status, tt.body, "geocode", "a")
			require.Error(t, err)
			assert.Equal(t, tt.want, err.Error())
			assert.Equal(t, 1, ExitCode(err))
		})
	}
}

func TestWarningsPrintWhenALaterRequestFails(t *testing.T) {
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if requests == 1 {
			_, _ = io.WriteString(w, `{"id":42,"status":{"state":"PROCESSING"},"_warnings":["credits_low: 1 left"]}`)
			return
		}
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"error":"Out of balance.","code":"credits_exhausted"}`)
	}))
	defer server.Close()

	var err error
	_, stderr := captureOutput(t, func() {
		err = Run(context.Background(), []string{
			"geocodio", "--api-key", "test-api-key", "--base-url", server.URL,
			"lists", "status", "42", "--watch",
		})
	})

	assert.Equal(t, 3, ExitCode(err))
	assert.Equal(t, "Warning: credits_low: 1 left\n", stderr)
}
