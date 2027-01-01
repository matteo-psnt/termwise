package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/zalando/go-keyring"
)

// ChatGPT runs OpenAI's "Sign in with ChatGPT" flow for open-source local
// apps, which lets requests to the Responses API draw on the user's ChatGPT
// plan instead of an API key.
//
// https://developers.openai.com/siwc/token-sharing-open-source
//
// The non-secret profile (host ID, issued client ID, account) lives in
// Dir/chatgpt.json and survives logout, as OpenAI asks. Tokens live in the
// keychain. Refresh tokens rotate on every use, so refreshing happens under a
// file lock shared by every termwise process.
type ChatGPT struct {
	// Dir holds chatgpt.json and the refresh lock (the termwise config dir).
	Dir string
	// Issuer defaults to https://auth.openai.com; tests point it at a fake.
	Issuer string
	// Open and ShowURL present the authorization page, as for OpenRouter.
	Open    func(url string) error
	ShowURL func(url string)
	// Timeout bounds the wait for the browser. Default 5 minutes.
	Timeout time.Duration
	// HTTP defaults to a client with a 15-second timeout.
	HTTP *http.Client
	// Now defaults to time.Now.
	Now func() time.Time
}

// ChatGPTProfile is the non-secret part of a sign-in.
type ChatGPTProfile struct {
	HostID   string `json:"host_id"`
	ClientID string `json:"client_id,omitempty"`
	Subject  string `json:"subject,omitempty"`
	Email    string `json:"email,omitempty"`
}

// chatGPTTokens is a usable token set. The ID token is checked at sign-in
// and not kept.
type chatGPTTokens struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	Scopes       []string  `json:"scopes"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// ErrChatGPTSignedOut means there is no usable sign-in: never signed in,
// logged out, or the session was ended on OpenAI's side.
var ErrChatGPTSignedOut = errors.New("not signed in to ChatGPT; run `tw login chatgpt`")

const (
	chatGPTIssuer   = "https://auth.openai.com"
	chatGPTResource = "https://api.openai.com/v1"
	// dynamicClient asks OpenAI to register this install on first sign-in;
	// the callback then carries the client ID to use from then on.
	dynamicClient   = "dynamic_agent_client"
	planScope       = "chatgpt.tokens.use.direct"
	keychainService = "termwise"
	keychainEntry   = "termwise-chatgpt"
	profileFile     = "chatgpt.json"
	tokensFile      = "chatgpt-tokens.json"
	lockFile        = "chatgpt.lock"
	// refreshMargin refreshes a little before expiry so a request started
	// now does not carry a token that dies mid-flight.
	refreshMargin = time.Minute
)

var chatGPTScopes = []string{"openid", "profile", "email", "offline_access", "resource.invoke", planScope}

// refreshEnded lists refresh errors after which only a new sign-in helps.
var refreshEnded = []string{
	"invalid_grant", "invalid_refresh_token", "token_expired",
	"refresh_token_expired", "refresh_token_invalidated", "refresh_token_reused",
}

func (c ChatGPT) issuer() string {
	if c.Issuer != "" {
		return c.Issuer
	}
	return chatGPTIssuer
}

func (c ChatGPT) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (c ChatGPT) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// Profile returns the saved profile; a zero profile if there is none.
func (c ChatGPT) Profile() (ChatGPTProfile, error) {
	var p ChatGPTProfile
	b, err := os.ReadFile(filepath.Join(c.Dir, profileFile))
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return p, fmt.Errorf("reading %s: %w", profileFile, err)
	}
	return p, nil
}

func (c ChatGPT) saveProfile(p ChatGPTProfile) error {
	if err := os.MkdirAll(c.Dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(c.Dir, profileFile+".tmp")
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(c.Dir, profileFile))
}

// keychainMu serialises keychain access within this process; the file lock
// covers other processes.
var keychainMu sync.Mutex

// Tokens are split: the 30-day refresh token goes in the keychain, the
// 1-hour access token in an owner-only file (ChatGPT's tokens are JWTs, too
// big together for one macOS keychain entry). If the refresh token alone is
// too big for the keychain, it goes in the file too.

func (c ChatGPT) loadTokens() (chatGPTTokens, error) {
	var t chatGPTTokens
	b, err := os.ReadFile(filepath.Join(c.Dir, tokensFile))
	if errors.Is(err, os.ErrNotExist) {
		return t, ErrChatGPTSignedOut
	}
	if err != nil {
		return t, err
	}
	if err := json.Unmarshal(b, &t); err != nil {
		return t, ErrChatGPTSignedOut
	}
	if t.RefreshToken == "" {
		keychainMu.Lock()
		rt, err := keyring.Get(keychainService, keychainEntry)
		keychainMu.Unlock()
		if errors.Is(err, keyring.ErrNotFound) {
			return t, ErrChatGPTSignedOut
		}
		if err != nil {
			return t, fmt.Errorf("reading the ChatGPT refresh token from the keychain: %w", err)
		}
		t.RefreshToken = rt
	}
	if t.RefreshToken == "" {
		return t, ErrChatGPTSignedOut
	}
	return t, nil
}

func (c ChatGPT) saveTokens(t chatGPTTokens) error {
	keychainMu.Lock()
	err := keyring.Set(keychainService, keychainEntry, t.RefreshToken)
	keychainMu.Unlock()
	switch {
	case err == nil:
		t.RefreshToken = "" // In the keychain; keep it out of the file.
	case errors.Is(err, keyring.ErrSetDataTooBig):
		// Keep it in the file; drop any stale keychain copy.
		keychainMu.Lock()
		_ = keyring.Delete(keychainService, keychainEntry)
		keychainMu.Unlock()
	default:
		return fmt.Errorf("saving the ChatGPT refresh token to the keychain: %w", err)
	}
	if err := os.MkdirAll(c.Dir, 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	tmp := filepath.Join(c.Dir, tokensFile+".tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(c.Dir, tokensFile))
}

func (c ChatGPT) clearTokens() error {
	keychainMu.Lock()
	err := keyring.Delete(keychainService, keychainEntry)
	keychainMu.Unlock()
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	if err := os.Remove(filepath.Join(c.Dir, tokensFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// lock takes the cross-process lock that guards token rotation.
func (c ChatGPT) lock() (func(), error) {
	if err := os.MkdirAll(c.Dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(c.Dir, lockFile), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close() //nolint:errcheck,gosec // Already failing.
		return nil, err
	}
	return func() {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN) //nolint:errcheck,gosec // Closing releases it anyway.
		f.Close()                                   //nolint:errcheck,gosec // Lock file only.
	}, nil
}

// Login signs in through the browser and saves the result. It returns the
// signed-in account's email (empty if OpenAI did not share one).
func (c ChatGPT) Login(ctx context.Context) (string, error) {
	timeout := c.Timeout
	if timeout == 0 {
		timeout = loginTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	prof, err := c.profileWithHostID()
	if err != nil {
		return "", err
	}
	grant, err := c.authorize(ctx, prof)
	if err != nil {
		return "", err
	}
	// Save the registration before the exchange, so a retry after a failed
	// exchange reuses it instead of registering again.
	prof.ClientID = grant.clientID
	if err := c.saveProfile(prof); err != nil {
		return "", err
	}
	tokens, id, err := c.exchange(ctx, grant, prof.Subject)
	if err != nil {
		return "", err
	}

	unlock, err := c.lock()
	if err != nil {
		return "", err
	}
	defer unlock()
	if err := c.saveTokens(tokens); err != nil {
		return "", err
	}
	prof.Subject, prof.Email = id.Subject, id.Email
	if err := c.saveProfile(prof); err != nil {
		return "", err
	}
	return prof.Email, nil
}

// profileWithHostID returns the saved profile, first giving it a host ID: that
// must exist before the first sign-in and never change.
func (c ChatGPT) profileWithHostID() (ChatGPTProfile, error) {
	prof, err := c.Profile()
	if err != nil || prof.HostID != "" {
		return prof, err
	}
	id, err := uuidV4()
	if err != nil {
		return prof, err
	}
	prof.HostID = "urn:uuid:" + id
	return prof, c.saveProfile(prof)
}

// codeGrant is what the browser came back with, and the secrets it was sent
// out with that the exchange has to repeat.
type codeGrant struct {
	code, clientID            string
	verifier, nonce, redirect string
}

// authorize sends the user to OpenAI's sign-in page and waits for the code.
func (c ChatGPT) authorize(ctx context.Context, prof ChatGPTProfile) (codeGrant, error) {
	var g codeGrant
	var err error
	if g.verifier, err = randomString(32); err != nil {
		return codeGrant{}, err
	}
	if g.nonce, err = randomString(16); err != nil {
		return codeGrant{}, err
	}
	state, err := randomString(16)
	if err != nil {
		return codeGrant{}, err
	}

	results := make(chan chatGPTCallback, 1)
	res, err := browserLogin[chatGPTCallback]{
		Handler: chatGPTCallbackHandler(state, results),
		Results: results,
		Page: func(port int) string {
			// OpenAI requires the literal 127.0.0.1; only the port may vary.
			g.redirect = fmt.Sprintf("http://127.0.0.1:%d/auth/callback", port)
			return c.authorizeURL(prof, g.redirect, g.verifier, state, g.nonce)
		},
		ShowURL: c.ShowURL,
		Open:    c.Open,
	}.wait(ctx)
	if err != nil {
		return codeGrant{}, err
	}
	if res.err != nil {
		return codeGrant{}, res.err
	}
	g.code = res.code
	g.clientID, err = issuedClientID(prof.ClientID, res.clientID)
	return g, err
}

// exchange trades the code for tokens, checking they are for this sign-in and,
// when subject is set, for that account.
func (c ChatGPT) exchange(ctx context.Context, g codeGrant, subject string) (chatGPTTokens, identity, error) {
	body, err := c.grant(ctx, url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {g.clientID},
		"code":          {g.code},
		"code_verifier": {g.verifier},
		"redirect_uri":  {g.redirect},
	})
	if err != nil {
		return chatGPTTokens{}, identity{}, err
	}
	if body.IDToken == "" {
		return chatGPTTokens{}, identity{}, errors.New("OpenAI returned no ID token")
	}
	id, err := c.verifyIDToken(ctx, body.IDToken, g.clientID, g.nonce, subject)
	if err != nil {
		return chatGPTTokens{}, identity{}, err
	}
	tokens, err := c.tokenSet(body, chatGPTTokens{})
	return tokens, id, err
}

func (c ChatGPT) authorizeURL(prof ChatGPTProfile, redirect, verifier, state, nonce string) string {
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{}
	if prof.ClientID == "" {
		q.Set("client_id", dynamicClient)
		q.Set("agent_name_hint", "termwise")
	} else {
		q.Set("client_id", prof.ClientID)
		if prof.Email != "" {
			q.Set("login_hint", prof.Email)
		}
	}
	q.Set("ext_agent_host_id", prof.HostID)
	q.Set("response_type", "code")
	q.Set("redirect_uri", redirect)
	q.Set("scope", strings.Join(chatGPTScopes, " "))
	q.Set("resource", chatGPTResource)
	q.Set("state", state)
	q.Set("nonce", nonce)
	q.Set("code_challenge", base64.RawURLEncoding.EncodeToString(sum[:]))
	q.Set("code_challenge_method", "S256")
	return c.issuer() + "/api/accounts/authorize?" + q.Encode()
}

// issuedClientID reconciles the saved client ID with the one the callback
// carried: a new install takes the issued one; a known install must not
// silently switch to another.
func issuedClientID(saved, returned string) (string, error) {
	switch {
	case returned == "" && saved == "":
		return "", errors.New("OpenAI did not return a client ID for this install")
	case returned != "" && saved != "" && returned != saved:
		return "", errors.New("OpenAI returned a different client ID than this install's; run `tw logout chatgpt` and sign in again")
	}
	id := cmpOr(saved, returned)
	if id == dynamicClient {
		return "", errors.New("OpenAI returned no registered client ID")
	}
	return id, nil
}

type chatGPTCallback struct {
	code, clientID string
	err            error
}

// chatGPTCallbackHandler takes the first callback with the right state and
// answers anything else with an error, without consuming the attempt.
func chatGPTCallbackHandler(state string, out chan<- chatGPTCallback) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /auth/callback", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		q := r.URL.Query()
		for _, k := range []string{"state", "code", "client_id", "error"} {
			if len(q[k]) > 1 {
				http.Error(w, "Sign-in could not be verified.", http.StatusBadRequest)
				return
			}
		}
		if q.Get("state") != state {
			http.Error(w, "This sign-in link does not match the one termwise started.", http.StatusBadRequest)
			return
		}
		var res chatGPTCallback
		switch {
		case q.Get("error") == "access_denied":
			res.err = errors.New("ChatGPT sign-in was cancelled")
		case q.Get("error") != "":
			res.err = fmt.Errorf("ChatGPT sign-in failed: %s", q.Get("error"))
		case q.Get("code") == "":
			res.err = errors.New("ChatGPT sign-in returned no code")
		default:
			res.code, res.clientID = q.Get("code"), q.Get("client_id")
		}
		if res.err != nil {
			http.Error(w, res.err.Error()+". You can close this tab.", http.StatusBadRequest)
		} else {
			_, _ = fmt.Fprintln(w, "termwise received your ChatGPT sign-in. You can close this tab.")
		}
		select {
		case out <- res:
		default:
		}
	})
	return mux
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
}

// oauthError is a failed token-endpoint call.
type oauthError struct {
	Status int
	Code   string
}

func (e *oauthError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("ChatGPT token request failed: HTTP %d (%s)", e.Status, e.Code)
	}
	return fmt.Sprintf("ChatGPT token request failed: HTTP %d", e.Status)
}

func (c ChatGPT) grant(ctx context.Context, form url.Values) (tokenResponse, error) {
	var out tokenResponse
	form.Set("resource", chatGPTResource)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.issuer()+"/api/accounts/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return out, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := c.client().Do(req)
	if err != nil {
		return out, fmt.Errorf("reaching ChatGPT sign-in: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck // Read-only body.
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error any `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&e)
		oe := &oauthError{Status: resp.StatusCode}
		switch v := e.Error.(type) {
		case string:
			oe.Code = v
		case map[string]any:
			oe.Code, _ = v["code"].(string)
		}
		return out, oe
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return out, fmt.Errorf("reading the ChatGPT token response: %w", err)
	}
	return out, nil
}

// tokenSet checks a token response and merges it over the previous set.
func (c ChatGPT) tokenSet(body tokenResponse, prev chatGPTTokens) (chatGPTTokens, error) {
	scopes := prev.Scopes
	if body.Scope != "" {
		scopes = strings.Fields(body.Scope)
	}
	if !slices.Contains(scopes, planScope) {
		return chatGPTTokens{}, errors.New("ChatGPT plan use was not granted; sign in again and allow termwise to use your plan")
	}
	if body.AccessToken == "" || strings.HasPrefix(body.AccessToken, "sk-") ||
		!strings.EqualFold(body.TokenType, "bearer") || body.ExpiresIn <= 0 {
		return chatGPTTokens{}, errors.New("ChatGPT returned an unusable token")
	}
	t := chatGPTTokens{
		AccessToken:  body.AccessToken,
		RefreshToken: cmpOr(body.RefreshToken, prev.RefreshToken),
		Scopes:       scopes,
		ExpiresAt:    c.now().Add(time.Duration(body.ExpiresIn) * time.Second),
	}
	if t.RefreshToken == "" {
		return chatGPTTokens{}, errors.New("ChatGPT returned no refresh token")
	}
	return t, nil
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

type identity struct {
	Subject string
	Email   string
}

// verifyIDToken checks the ID token's signature against OpenAI's keys and
// its issuer, audience, lifetime, nonce and (when known) account.
func (c ChatGPT) verifyIDToken(ctx context.Context, raw, clientID, nonce, subject string) (identity, error) {
	fail := func(why string) (identity, error) {
		return identity{}, fmt.Errorf("ChatGPT sign-in could not be verified: %s", why)
	}
	tok, err := jwt.ParseSigned(raw, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil {
		return fail("malformed ID token")
	}
	keys, err := c.jwks(ctx)
	if err != nil {
		return identity{}, err
	}
	var std jwt.Claims
	var extra struct {
		Nonce string `json:"nonce"`
		Email string `json:"email"`
		AZP   string `json:"azp"`
	}
	if err := tok.Claims(keys, &std, &extra); err != nil {
		return fail("bad signature")
	}
	if std.Expiry == nil || std.IssuedAt == nil || std.Subject == "" {
		return fail("missing claims")
	}
	if err := std.ValidateWithLeeway(jwt.Expected{
		Issuer:      c.issuer(),
		AnyAudience: jwt.Audience{clientID},
		Time:        c.now(),
	}, 5*time.Second); err != nil {
		return fail(err.Error())
	}
	if extra.AZP != "" && extra.AZP != clientID {
		return fail("token was issued to another app")
	}
	if nonce != "" && extra.Nonce != nonce {
		return fail("nonce mismatch")
	}
	if subject != "" && std.Subject != subject {
		return fail("signed in as a different account than before; run `tw logout chatgpt` first")
	}
	return identity{Subject: std.Subject, Email: extra.Email}, nil
}

func (c ChatGPT) jwks(ctx context.Context) (*jose.JSONWebKeySet, error) {
	var keys jose.JSONWebKeySet
	if err := c.getJSON(ctx, c.issuer()+"/.well-known/jwks.json", &keys); err != nil {
		return nil, fmt.Errorf("fetching OpenAI's signing keys: %w", err)
	}
	return &keys, nil
}

func (c ChatGPT) getJSON(ctx context.Context, u string, dest any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := c.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close() //nolint:errcheck // Read-only body.
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(dest)
}

// Token returns an access token for a ChatGPT plan request, refreshing it
// first when it is about to expire.
func (c ChatGPT) Token(ctx context.Context) (string, error) {
	t, err := c.loadTokens()
	if err != nil {
		return "", err
	}
	if c.now().Add(refreshMargin).Before(t.ExpiresAt) {
		return t.AccessToken, nil
	}

	unlock, err := c.lock()
	if err != nil {
		return "", err
	}
	defer unlock()
	// Another process may have refreshed while we waited for the lock.
	if t, err = c.loadTokens(); err != nil {
		return "", err
	}
	if c.now().Add(refreshMargin).Before(t.ExpiresAt) {
		return t.AccessToken, nil
	}
	prof, err := c.Profile()
	if err != nil {
		return "", err
	}
	if prof.ClientID == "" {
		return "", ErrChatGPTSignedOut
	}

	body, err := c.grant(ctx, url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {prof.ClientID},
		"refresh_token": {t.RefreshToken},
	})
	var oe *oauthError
	if errors.As(err, &oe) && slices.Contains(refreshEnded, oe.Code) {
		_ = c.clearTokens()
		return "", fmt.Errorf("your ChatGPT session ended (%s): %w", oe.Code, ErrChatGPTSignedOut)
	}
	if err != nil {
		return "", err
	}
	if body.IDToken != "" {
		if _, err := c.verifyIDToken(ctx, body.IDToken, prof.ClientID, "", prof.Subject); err != nil {
			// The old refresh token may already be spent; keep the newest
			// one so logout can still revoke it, but stop using the session.
			if body.RefreshToken != "" {
				t.RefreshToken = body.RefreshToken
			}
			t.AccessToken, t.ExpiresAt = "", time.Time{}
			_ = c.saveTokens(t)
			return "", err
		}
	}
	next, err := c.tokenSet(body, t)
	if err != nil {
		return "", err
	}
	if err := c.saveTokens(next); err != nil {
		return "", err
	}
	return next.AccessToken, nil
}

// Logout revokes the session at OpenAI and forgets the tokens. The profile
// (host and client ID) is kept so the next sign-in reuses the registration.
// revoked reports whether OpenAI confirmed the revocation.
func (c ChatGPT) Logout(ctx context.Context) (revoked bool, err error) {
	unlock, err := c.lock()
	if err != nil {
		return false, err
	}
	defer unlock()
	t, err := c.loadTokens()
	if errors.Is(err, ErrChatGPTSignedOut) {
		return false, err
	}
	if err != nil {
		return false, err
	}
	prof, err := c.Profile()
	if err != nil {
		return false, err
	}
	revoked = c.revoke(ctx, t.RefreshToken, prof.ClientID)
	return revoked, c.clearTokens()
}

func (c ChatGPT) revoke(ctx context.Context, refreshToken, clientID string) bool {
	var conf struct {
		Issuer     string `json:"issuer"`
		Revocation string `json:"revocation_endpoint"`
	}
	if err := c.getJSON(ctx, c.issuer()+"/.well-known/openid-configuration", &conf); err != nil {
		return false
	}
	// Only ever send the token back to OpenAI's own sign-in origin.
	u, err := url.Parse(conf.Revocation)
	if err != nil || conf.Issuer != c.issuer() || u.Scheme+"://"+u.Host != c.issuer() || u.User != nil {
		return false
	}
	form := url.Values{
		"token":           {refreshToken},
		"token_type_hint": {"refresh_token"},
		"client_id":       {clientID},
	}
	for attempt := range 2 {
		if attempt > 0 {
			time.Sleep(200 * time.Millisecond)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, conf.Revocation, strings.NewReader(form.Encode()))
		if err != nil {
			return false
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, err := c.client().Do(req)
		if err != nil {
			continue
		}
		resp.Body.Close() //nolint:errcheck,gosec // Body unused.
		if resp.StatusCode == http.StatusOK {
			return true
		}
		if resp.StatusCode < 500 {
			return false
		}
	}
	return false
}

func uuidV4() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// ConfigDir is where termwise keeps its config, and so the ChatGPT profile
// and refresh lock: ~/.config/termwise.
func ConfigDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "termwise"), nil
}
