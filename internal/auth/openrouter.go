// Package auth runs browser logins that end in a credential termwise can use.
package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"
)

// OpenRouter runs OpenRouter's OAuth PKCE flow. The result is an ordinary
// OpenRouter API key the user owns and can revoke or cap from their account;
// there is no token to refresh.
//
// https://openrouter.ai/docs/use-cases/oauth-pkce
type OpenRouter struct {
	// AuthURL and KeysURL default to openrouter.ai; tests point them at a
	// local server.
	AuthURL string
	KeysURL string
	// Open shows the authorization page, normally by launching a browser.
	// The URL is also returned through ShowURL so it can be printed when no
	// browser opens.
	Open    func(url string) error
	ShowURL func(url string)
	// Timeout bounds the wait for the user to finish in the browser.
	Timeout time.Duration
}

const (
	openRouterAuthURL = "https://openrouter.ai/auth"
	openRouterKeysURL = "https://openrouter.ai/api/v1/auth/keys"
	loginTimeout      = 5 * time.Minute
)

// Login opens the authorization page, waits for the browser to come back to
// a one-shot server on localhost, and exchanges the code for an API key.
func (o OpenRouter) Login(ctx context.Context) (string, error) {
	authURL, keysURL := o.AuthURL, o.KeysURL
	if authURL == "" {
		authURL = openRouterAuthURL
	}
	if keysURL == "" {
		keysURL = openRouterKeysURL
	}
	timeout := o.Timeout
	if timeout == 0 {
		timeout = loginTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	verifier, err := randomString(32)
	if err != nil {
		return "", err
	}
	state, err := randomString(16)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	// Any localhost port is accepted as a callback, so let the OS pick one.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("starting the login callback server: %w", err)
	}
	callback := fmt.Sprintf("http://localhost:%d/callback", ln.Addr().(*net.TCPAddr).Port)

	codes := make(chan callbackResult, 1)
	srv := &http.Server{Handler: callbackHandler(state, codes), ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)  //nolint:errcheck // Serve returns ErrServerClosed on shutdown.
	defer srv.Close() //nolint:errcheck // Shutting down a one-shot server.

	q := url.Values{}
	q.Set("callback_url", callback)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	q.Set("state", state)
	q.Set("key_label", "termwise")
	page := authURL + "?" + q.Encode()
	if o.ShowURL != nil {
		o.ShowURL(page)
	}
	if o.Open != nil {
		_ = o.Open(page) // The printed URL is the fallback.
	}

	var res callbackResult
	select {
	case res = <-codes:
	case <-ctx.Done():
		return "", fmt.Errorf("login timed out or was cancelled: %w", ctx.Err())
	}
	if res.err != nil {
		return "", res.err
	}
	return exchangeCode(ctx, keysURL, res.code, verifier)
}

type callbackResult struct {
	code string
	err  error
}

// callbackHandler accepts the first callback carrying the expected state and
// ignores everything else (favicon requests, stray hits on the port).
func callbackHandler(state string, out chan<- callbackResult) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		var res callbackResult
		switch {
		case q.Get("state") != state:
			http.Error(w, "This login link does not match the one termwise started. Run the login again.", http.StatusBadRequest)
			res.err = errors.New("login callback had the wrong state; run the login again")
		case q.Get("code") == "":
			http.Error(w, "No authorization code came back. Run the login again.", http.StatusBadRequest)
			res.err = errors.New("login was denied or returned no code")
		default:
			res.code = q.Get("code")
			_, _ = fmt.Fprintln(w, "termwise is signed in to OpenRouter. You can close this tab.")
		}
		select {
		case out <- res:
		default:
		}
	})
	return mux
}

func exchangeCode(ctx context.Context, keysURL, code, verifier string) (string, error) {
	body, err := json.Marshal(map[string]string{
		"code":                  code,
		"code_verifier":         verifier,
		"code_challenge_method": "S256",
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, keysURL, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("exchanging the login code: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck // Read-only body.
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return "", fmt.Errorf("exchanging the login code: HTTP %d: %s", resp.StatusCode, bytes.TrimSpace(msg))
	}
	var out struct {
		Key string `json:"key"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("reading the login response: %w", err)
	}
	if out.Key == "" {
		return "", errors.New("OpenRouter returned no key")
	}
	return out.Key, nil
}

func randomString(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
