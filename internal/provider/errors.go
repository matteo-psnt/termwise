package provider

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"charm.land/fantasy"
)

// MapError converts an error from a provider call into an *Error with a
// user-facing reason. Cancellation passes through untouched so callers can
// tell an interrupt from a failure.
func MapError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return NewError(ErrTimeout, "Request timed out.", err)
	}
	var already *Error
	if errors.As(err, &already) {
		return already
	}
	var pe *fantasy.ProviderError
	if errors.As(err, &pe) {
		if pe.ContextTooLargeErr {
			return NewError(ErrInputTooLarge, "Input too large for this model. Try piping less data.", err)
		}
		if pe.AuthError {
			return NewError(ErrAuth, "API key invalid or expired.", err)
		}
		return fromStatus(pe.StatusCode, providerErrorText(pe), err)
	}
	return NewError(ErrProvider, err.Error(), err)
}

// StatusError builds an *Error from a non-2xx HTTP response, for the few calls
// (model listing) that go straight to the provider's API.
func StatusError(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	text := strings.TrimSpace(string(body))
	if text == "" {
		text = resp.Status
	}
	return fromStatus(resp.StatusCode, text, fmt.Errorf("HTTP %d: %s", resp.StatusCode, text))
}

// statusOverloaded is what Anthropic answers when it has no capacity.
const statusOverloaded = 529

func fromStatus(status int, text string, err error) *Error {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return NewError(ErrAuth, "API key invalid or expired.", err)
	case http.StatusTooManyRequests:
		return NewError(ErrRateLimit, "Rate limited. Try again in a moment.", err)
	case http.StatusRequestTimeout, http.StatusGatewayTimeout:
		return NewError(ErrTimeout, "Request timed out.", err)
	case http.StatusServiceUnavailable, statusOverloaded:
		return NewError(ErrProvider, "The provider is overloaded. Try again in a moment.", err)
	case http.StatusNotFound:
		return NewError(ErrModelNotFound, "Model not found.", err)
	case http.StatusBadRequest:
		if strings.Contains(text, "too large") || strings.Contains(text, "too long") {
			return NewError(ErrInputTooLarge, "Input too large for this model. Try piping less data.", err)
		}
	}
	if status >= http.StatusInternalServerError {
		return NewError(ErrProvider, fmt.Sprintf("The provider had a server error (HTTP %d). Try again in a moment.", status), err)
	}
	return NewError(ErrProvider, text, err)
}

func providerErrorText(pe *fantasy.ProviderError) string {
	switch {
	case pe.Message != "":
		return pe.Message
	case len(pe.ResponseBody) > 0:
		return strings.TrimSpace(string(pe.ResponseBody))
	case pe.Title != "":
		return pe.Title
	default:
		return pe.Error()
	}
}
