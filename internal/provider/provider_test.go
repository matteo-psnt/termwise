package provider

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// The registry is package-global and Register is init-time-only in production,
// so each test swaps in an empty one and puts the real state back afterwards.
func withEmptyRegistry(t *testing.T) {
	t.Helper()
	savedRegistry, savedOrder := registry, order
	registry, order = map[string]Info{}, nil
	t.Cleanup(func() { registry, order = savedRegistry, savedOrder })
}

func stubFactory(Config) (AgentClient, error) { return nil, nil }

func TestRegisterAndLookup(t *testing.T) {
	withEmptyRegistry(t)
	Register(Info{Name: "alpha", DisplayName: "Alpha", DefaultEnvVar: "ALPHA_KEY", Factory: stubFactory})

	info, ok := Lookup("alpha")
	if !ok {
		t.Fatal("registered provider was not found")
	}
	if info.DisplayName != "Alpha" || info.DefaultEnvVar != "ALPHA_KEY" {
		t.Errorf("info = %+v, want the registered metadata", info)
	}

	if _, ok := Lookup("nope"); ok {
		t.Error("an unregistered name was found")
	}
}

// Catalog and Names both report registration order, which is what drives the
// order providers appear in the config UI.
func TestCatalogAndNamesPreserveRegistrationOrder(t *testing.T) {
	withEmptyRegistry(t)
	for _, name := range []string{"gamma", "alpha", "beta"} {
		Register(Info{Name: name, Factory: stubFactory})
	}

	want := []string{"gamma", "alpha", "beta"}

	names := Names()
	if len(names) != len(want) {
		t.Fatalf("got %d names, want %d", len(names), len(want))
	}
	for i, name := range want {
		if names[i] != name {
			t.Errorf("name %d = %q, want %q", i, names[i], name)
		}
	}

	catalog := Catalog()
	if len(catalog) != len(want) {
		t.Fatalf("got %d catalog entries, want %d", len(catalog), len(want))
	}
	for i, name := range want {
		if catalog[i].Name != name {
			t.Errorf("catalog entry %d = %q, want %q", i, catalog[i].Name, name)
		}
	}
}

// Both accessors hand out copies. A caller that sorts or truncates the result
// must not reorder the registry for everyone else.
func TestNamesAndCatalogReturnCopies(t *testing.T) {
	withEmptyRegistry(t)
	Register(Info{Name: "alpha", Factory: stubFactory})
	Register(Info{Name: "beta", Factory: stubFactory})

	Names()[0] = "clobbered"
	Catalog()[0].Name = "clobbered"

	if got := Names()[0]; got != "alpha" {
		t.Errorf("registry order was mutated through a returned slice: %q", got)
	}
	if got := Catalog()[0].Name; got != "alpha" {
		t.Errorf("catalog was mutated through a returned slice: %q", got)
	}
}

func TestHasNoAuth(t *testing.T) {
	withEmptyRegistry(t)
	Register(Info{Name: "ollama", NoAuth: true, Factory: stubFactory})
	Register(Info{Name: "anthropic", DefaultEnvVar: "ANTHROPIC_API_KEY", Factory: stubFactory})

	if !HasNoAuth("ollama") {
		t.Error("ollama should report as needing no auth")
	}
	if HasNoAuth("anthropic") {
		t.Error("anthropic should report as needing auth")
	}
	if HasNoAuth("unregistered") {
		t.Error("an unknown provider should not report as needing no auth")
	}
}

// Registering twice, or without the fields a client cannot be built from, is a
// programming error caught at init — so it panics rather than returning an error
// nothing is positioned to handle.
func TestRegisterPanics(t *testing.T) {
	tests := []struct {
		name string
		info Info
	}{
		{name: "no name", info: Info{Factory: stubFactory}},
		{name: "no factory", info: Info{Name: "alpha"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			withEmptyRegistry(t)
			defer func() {
				if recover() == nil {
					t.Error("expected a panic, got none")
				}
			}()
			Register(tt.info)
		})
	}

	t.Run("duplicate", func(t *testing.T) {
		withEmptyRegistry(t)
		Register(Info{Name: "alpha", Factory: stubFactory})
		defer func() {
			if recover() == nil {
				t.Error("expected a panic on duplicate registration, got none")
			}
		}()
		Register(Info{Name: "alpha", Factory: stubFactory})
	})
}

func TestNewClientCallsTheRegisteredFactory(t *testing.T) {
	withEmptyRegistry(t)

	var gotCfg Config
	Register(Info{Name: "alpha", Factory: func(cfg Config) (AgentClient, error) {
		gotCfg = cfg
		return nil, nil
	}})

	if _, err := NewClient("alpha", Config{APIKey: "k", Model: "m", BaseURL: "u"}); err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if gotCfg.APIKey != "k" || gotCfg.Model != "m" || gotCfg.BaseURL != "u" {
		t.Errorf("factory got %+v, want the config passed through", gotCfg)
	}
}

// The error for an unknown provider lists what is registered — that list is the
// only hint a user gets after a typo in config.toml.
func TestNewClientUnknownProviderNamesTheAlternatives(t *testing.T) {
	withEmptyRegistry(t)
	Register(Info{Name: "anthropic", Factory: stubFactory})

	_, err := NewClient("anthropik", Config{})
	if err == nil {
		t.Fatal("expected an error for an unknown provider, got nil")
	}
	if got := err.Error(); !strings.Contains(got, "anthropik") || !strings.Contains(got, "anthropic") {
		t.Errorf("error %q should name both the typo and the registered provider", got)
	}
}

func TestNewClientPropagatesFactoryError(t *testing.T) {
	withEmptyRegistry(t)
	wantErr := errors.New("bad key")
	Register(Info{Name: "alpha", Factory: func(Config) (AgentClient, error) { return nil, wantErr }})

	if _, err := NewClient("alpha", Config{}); !errors.Is(err, wantErr) {
		t.Errorf("err = %v, want it to wrap %v", err, wantErr)
	}
}

func TestToolNames(t *testing.T) {
	got := ToolNames([]ToolDef{{Name: "read"}, {Name: "bash"}, {Name: "command"}})
	want := []string{"read", "bash", "command"}

	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("name %d = %q, want %q", i, got[i], want[i])
		}
	}
	if names := ToolNames(nil); len(names) != 0 {
		t.Errorf("ToolNames(nil) = %v, want empty", names)
	}
}

// Error shows the user-facing reason but keeps the technical cause reachable
// through errors.Is/As for logging.
func TestErrorUnwrapsToTheCause(t *testing.T) {
	cause := errors.New("HTTP 401 from api.anthropic.com")
	err := NewError(ErrAuth, "API key invalid or expired.", cause)

	if err.Error() != "API key invalid or expired." {
		t.Errorf("message = %q, want the user-facing reason", err.Error())
	}
	if !errors.Is(err, cause) {
		t.Error("the underlying cause is not reachable through errors.Is")
	}

	var provErr *Error
	if !errors.As(error(err), &provErr) || provErr.Kind != ErrAuth {
		t.Errorf("errors.As did not recover the kind, got %+v", provErr)
	}
}

// AgentClient must remain assignable to Client — the config layer stores the
// broader interface and narrows to it.
func TestAgentClientSatisfiesClient(t *testing.T) {
	var agent AgentClient = stubAgentClient{}
	var client Client = agent
	if client.Name() != "stub" {
		t.Errorf("Name() = %q, want %q", client.Name(), "stub")
	}
}

type stubAgentClient struct{}

func (stubAgentClient) Name() string { return "stub" }

func (stubAgentClient) ListModels(context.Context) ([]Model, error) { return nil, nil }

func (stubAgentClient) Complete(context.Context, CompleteRequest) (*CompleteResponse, error) {
	return nil, nil
}

func (stubAgentClient) Chat(context.Context, ChatRequest) (*ChatResponse, error) { return nil, nil }
