package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// fakeOpenRouter stands in for openrouter.ai: /auth "approves" by redirecting
// to the callback, /keys checks the PKCE pair and returns a key.
type fakeOpenRouter struct {
	t         *testing.T
	challenge string
	gotBody   map[string]string
}

func (f *fakeOpenRouter) server() *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/auth", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("code_challenge_method") != "S256" {
			f.t.Errorf("method = %q", q.Get("code_challenge_method"))
		}
		f.challenge = q.Get("code_challenge")
		cb, _ := url.Parse(q.Get("callback_url"))
		if cb.Hostname() != "localhost" {
			f.t.Errorf("callback host = %q", cb.Hostname())
		}
		cq := cb.Query()
		cq.Set("code", "the-code")
		cq.Set("state", q.Get("state"))
		cb.RawQuery = cq.Encode()
		http.Redirect(w, r, cb.String(), http.StatusFound)
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&f.gotBody)
		sum := sha256.Sum256([]byte(f.gotBody["code_verifier"]))
		if base64.RawURLEncoding.EncodeToString(sum[:]) != f.challenge || f.gotBody["code"] != "the-code" {
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"error":"Invalid code or code_verifier"}`)) //nolint:errcheck,gosec // Test server.
			return
		}
		w.Write([]byte(`{"key":"sk-or-v1-test"}`)) //nolint:errcheck,gosec // Test server.
	})
	return httptest.NewServer(mux)
}

// browse plays the browser: follow the authorization page to the callback.
func browse(t *testing.T) func(string) error {
	return func(u string) error {
		go func() {
			resp, err := http.Get(u) //nolint:gosec,noctx // Test browser.
			if err != nil {
				t.Errorf("browser: %v", err)
				return
			}
			resp.Body.Close() //nolint:errcheck,gosec // Test browser.
		}()
		return nil
	}
}

func TestOpenRouterLogin(t *testing.T) {
	f := &fakeOpenRouter{t: t}
	srv := f.server()
	defer srv.Close()

	var shown string
	key, err := OpenRouter{
		AuthURL: srv.URL + "/auth",
		KeysURL: srv.URL + "/keys",
		Open:    browse(t),
		ShowURL: func(u string) { shown = u },
		Timeout: 5 * time.Second,
	}.Login(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if key != "sk-or-v1-test" {
		t.Errorf("key = %q", key)
	}
	if !strings.HasPrefix(shown, srv.URL+"/auth?") {
		t.Errorf("shown URL = %q", shown)
	}
	if f.gotBody["code_challenge_method"] != "S256" {
		t.Errorf("exchange body = %v", f.gotBody)
	}
}

func TestOpenRouterLoginRejectsWrongState(t *testing.T) {
	_, err := OpenRouter{
		AuthURL: "http://unused.invalid/auth",
		KeysURL: "http://unused.invalid/keys",
		Open: func(u string) error {
			p, _ := url.Parse(u)
			cb := p.Query().Get("callback_url") + "?code=x&state=forged"
			go http.Get(cb) //nolint:errcheck,gosec,noctx // Test browser.
			return nil
		},
		Timeout: 5 * time.Second,
	}.Login(context.Background())
	if err == nil || !strings.Contains(err.Error(), "state") {
		t.Fatalf("err = %v", err)
	}
}

func TestOpenRouterLoginTimesOut(t *testing.T) {
	_, err := OpenRouter{Timeout: 50 * time.Millisecond}.Login(context.Background())
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err = %v", err)
	}
}

func TestExchangeFailureSurfacesTheServerMessage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{"error":"Authorization code expired"}`)) //nolint:errcheck,gosec // Test server.
	}))
	defer srv.Close()
	_, err := exchangeCode(context.Background(), srv.URL, "c", "v")
	if err == nil || !strings.Contains(err.Error(), "expired") || !strings.Contains(err.Error(), "403") {
		t.Fatalf("err = %v", err)
	}
}
