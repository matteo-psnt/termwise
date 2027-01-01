package provider

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"charm.land/fantasy"
)

func TestExplain(t *testing.T) {
	withEmptyRegistry(t)
	registry["acme"] = Info{Name: "acme", DisplayName: "Acme"}
	registry["local"] = Info{Name: "local", DisplayName: "Local", NoAuth: true}
	registry["login"] = Info{Name: "login", DisplayName: "Login", LoginOnly: true}

	_, refused := http.Get("http://127.0.0.1:1") //nolint:bodyclose,noctx // Nothing listens there.
	status := func(code int) error { return &fantasy.ProviderError{StatusCode: code, Message: "raw"} }
	signIn := NewError(ErrAuth, "run `tw login`", nil)

	for name, tc := range map[string]struct {
		provider string
		err      error
		want     []string
	}{
		"bad key":              {"acme", status(401), []string{"Acme rejected the API key", "config`"}},
		"unknown model":        {"acme", status(404), []string{`Acme has no model "m1"`, "config model list"}},
		"unreachable":          {"acme", refused, []string{"Can't reach Acme", "connection refused", "network"}},
		"unreachable, retried": {"acme", &fantasy.RetryError{Errors: []error{refused}}, []string{"Can't reach Acme"}},
		"local server is down": {"local", refused, []string{"Can't reach Local", "Is it running?"}},
		"login has its own":    {"login", signIn, []string{"run `tw login`"}},
		"other errors stay":    {"acme", status(429), []string{"Rate limited"}},
		"unregistered":         {"who", status(401), []string{"API key invalid"}},
	} {
		t.Run(name, func(t *testing.T) {
			got := Explain(tc.provider, "m1", tc.err)
			for _, want := range tc.want {
				if !strings.Contains(got.Error(), want) {
					t.Errorf("%q lacks %q", got, want)
				}
			}
		})
	}
	if err := Explain("acme", "m1", nil); err != nil {
		t.Errorf("nil became %v", err)
	}
	if err := Explain("acme", "m1", context.Canceled); !errors.Is(err, context.Canceled) {
		t.Errorf("cancel became %v", err)
	}
}
