// Package api provides a client for the Geocodio API.
package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// APIError represents an error response from the Geocodio API.
type APIError struct {
	StatusCode int
	Message    string
	Code       string
	ResetsAt   string
	ActionURL  string
}

func (e *APIError) Error() string {
	message := e.Message
	if message == "" {
		message = http.StatusText(e.StatusCode)
	}
	text := fmt.Sprintf("geocodio API error (%d): %s", e.StatusCode, message)

	if e.balanceBlocked() {
		if e.ActionURL != "" {
			text += "\n" + e.ActionURL
		}
		if e.ResetsAt != "" {
			text += "\nResets at: " + e.ResetsAt
		}
	}
	return text
}

// balanceBlocked matches on the code, because the status is 403 for most
// requests and 402 when creating a distance job.
func (e *APIError) balanceBlocked() bool {
	switch e.Code {
	case "free_tier_exhausted", "credits_exhausted", "usage_limit_reached":
		return true
	}
	return false
}

// IsBalanceBlocked reports whether the API refused the request because the
// account has no balance left.
func IsBalanceBlocked(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.balanceBlocked()
}

// parseAPIError attempts to parse an error response from the API.
func parseAPIError(resp *http.Response) error {
	apiErr := &APIError{
		StatusCode: resp.StatusCode,
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return apiErr
	}

	// HTML pages, such as the one sent for a rate limit, are not worth printing.
	if bytes.HasPrefix(bytes.TrimSpace(body), []byte("<")) {
		if resp.StatusCode == http.StatusTooManyRequests {
			apiErr.Message = "rate limit reached, wait a moment and try again"
		}
		return apiErr
	}

	// "error" is usually the text, but validation errors send an object of
	// field messages there and put the text in "message".
	var errResp struct {
		Error     json.RawMessage `json:"error"`
		Message   string          `json:"message"`
		Code      string          `json:"code"`
		ResetsAt  string          `json:"resets_at"`
		ActionURL string          `json:"action_url"`
	}
	if err := json.Unmarshal(body, &errResp); err != nil {
		apiErr.Message = string(body)
		return apiErr
	}
	apiErr.Code = errResp.Code
	apiErr.ResetsAt = errResp.ResetsAt
	apiErr.ActionURL = errResp.ActionURL

	var text string
	_ = json.Unmarshal(errResp.Error, &text)
	switch {
	case text != "":
		apiErr.Message = text
	case errResp.Message != "":
		apiErr.Message = errResp.Message
	default:
		apiErr.Message = string(body)
	}

	return apiErr
}

// IsNotFound returns true if the error is a 404 Not Found error.
func IsNotFound(err error) bool {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.StatusCode == http.StatusNotFound
	}
	return false
}

// IsRateLimited returns true if the error is a 429 rate limit error.
func IsRateLimited(err error) bool {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.StatusCode == http.StatusTooManyRequests
	}
	return false
}

// IsUnauthorized returns true if the error is a 401/403 authentication error.
func IsUnauthorized(err error) bool {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.StatusCode == http.StatusUnauthorized || apiErr.StatusCode == http.StatusForbidden
	}
	return false
}
