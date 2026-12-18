package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/zalando/go-keyring"
)

// fakeOpenAI stands in for auth.openai.com: it registers a client on first
// sign-in, checks PKCE, signs ID tokens and rotates refresh tokens.
type fakeOpenAI struct {
	t   *testing.T
	srv *httptest.Server
	key *rsa.PrivateKey

	mu         sync.Mutex
	authorize  url.Values // last authorization request
	challenge  string
	refresh    string // the one valid refresh token
	refreshes  atomic.Int32
	revoked    []string
	scope      string // granted scope; defaults to all
	audience   string // overrides the ID token audience
	refreshErr string // error code to return on refresh
}

func newFakeOpenAI(t *testing.T) *fakeOpenAI {
	t.Helper()
	keyring.MockInit()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeOpenAI{t: t, key: key, scope: strings.Join(chatGPTScopes, " ")}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/accounts/authorize", f.handleAuthorize)
	mux.HandleFunc("POST /api/accounts/oauth/token", f.handleToken)
	mux.HandleFunc("GET /.well-known/jwks.json", func(w http.ResponseWriter, _ *http.Request) {
		set := jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"}}}
		json.NewEncoder(w).Encode(set) //nolint:errcheck,gosec // Test server.
	})
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"issuer":%q,"revocation_endpoint":%q}`, f.srv.URL, f.srv.URL+"/revoke") //nolint:errcheck,gosec // Test server.
	})
	mux.HandleFunc("POST /revoke", func(_ http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		f.revoked = append(f.revoked, r.PostForm.Get("token"))
		f.mu.Unlock()
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeOpenAI) handleAuthorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f.mu.Lock()
	f.authorize = q
	f.challenge = q.Get("code_challenge")
	f.mu.Unlock()
	cb, _ := url.Parse(q.Get("redirect_uri"))
	cq := url.Values{"code": {"code-1"}, "state": {q.Get("state")}}
	if q.Get("client_id") == dynamicClient {
		cq.Set("client_id", "oaiapp_test")
	}
	cb.RawQuery = cq.Encode()
	http.Redirect(w, r, cb.String(), http.StatusFound)
}

func (f *fakeOpenAI) handleToken(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	p := r.PostForm
	f.mu.Lock()
	defer f.mu.Unlock()
	if p.Get("resource") != chatGPTResource {
		f.t.Errorf("token request without resource: %v", p)
	}
	fail := func(code string) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprintf(w, `{"error":%q}`, code) //nolint:errcheck,gosec // Test server.
	}
	nonce := ""
	switch p.Get("grant_type") {
	case "authorization_code":
		sum := sha256.Sum256([]byte(p.Get("code_verifier")))
		if base64.RawURLEncoding.EncodeToString(sum[:]) != f.challenge || p.Get("redirect_uri") != f.authorize.Get("redirect_uri") {
			fail("invalid_grant")
			return
		}
		nonce = f.authorize.Get("nonce")
	case "refresh_token":
		if f.refreshErr != "" {
			fail(f.refreshErr)
			return
		}
		if p.Get("refresh_token") != f.refresh {
			fail("refresh_token_reused")
			return
		}
		f.refreshes.Add(1)
	default:
		fail("unsupported_grant_type")
		return
	}
	n := f.refreshes.Load()
	f.refresh = fmt.Sprintf("rt-%d", n)
	aud := p.Get("client_id")
	if f.audience != "" {
		aud = f.audience
	}
	json.NewEncoder(w).Encode(map[string]any{ //nolint:errcheck,gosec // Test server.
		"access_token":  fmt.Sprintf("at-%d", n),
		"refresh_token": f.refresh,
		"id_token":      f.idToken(aud, nonce),
		"token_type":    "Bearer",
		"expires_in":    3600,
		"scope":         f.scope,
	})
}

func (f *fakeOpenAI) idToken(aud, nonce string) string {
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: f.key, KeyID: "k1"}}, (&jose.SignerOptions{}).WithType("JWT"))
	if err != nil {
		f.t.Fatal(err)
	}
	now := time.Now()
	std := jwt.Claims{
		Issuer: f.srv.URL, Subject: "user-1", Audience: jwt.Audience{aud},
		IssuedAt: jwt.NewNumericDate(now), Expiry: jwt.NewNumericDate(now.Add(time.Hour)),
	}
	extra := map[string]any{"email": "me@example.com"}
	if nonce != "" {
		extra["nonce"] = nonce
	}
	s, err := jwt.Signed(signer).Claims(std).Claims(extra).Serialize()
	if err != nil {
		f.t.Fatal(err)
	}
	return s
}

func (f *fakeOpenAI) client(t *testing.T) ChatGPT {
	return ChatGPT{Dir: t.TempDir(), Issuer: f.srv.URL, Open: browse(t), Timeout: 5 * time.Second}
}

func TestChatGPTFirstLoginRegistersThisInstall(t *testing.T) {
	f := newFakeOpenAI(t)
	c := f.client(t)
	email, err := c.Login(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if email != "me@example.com" {
		t.Errorf("email = %q", email)
	}
	q := f.authorize
	if q.Get("client_id") != dynamicClient || q.Get("agent_name_hint") != "termwise" {
		t.Errorf("first sign-in should register: %v", q)
	}
	if !strings.HasPrefix(q.Get("redirect_uri"), "http://127.0.0.1:") || !strings.HasPrefix(q.Get("ext_agent_host_id"), "urn:uuid:") {
		t.Errorf("redirect/host = %q %q", q.Get("redirect_uri"), q.Get("ext_agent_host_id"))
	}
	prof, _ := c.Profile()
	if prof.ClientID != "oaiapp_test" || prof.Subject != "user-1" {
		t.Errorf("profile = %+v", prof)
	}
	if tok, err := c.Token(context.Background()); err != nil || tok != "at-0" {
		t.Errorf("Token = %q, %v", tok, err)
	}
}

func TestChatGPTSecondLoginReusesTheRegistration(t *testing.T) {
	f := newFakeOpenAI(t)
	c := f.client(t)
	if _, err := c.Login(context.Background()); err != nil {
		t.Fatal(err)
	}
	host := f.authorize.Get("ext_agent_host_id")
	if _, err := c.Login(context.Background()); err != nil {
		t.Fatal(err)
	}
	q := f.authorize
	if q.Get("client_id") != "oaiapp_test" || q.Has("agent_name_hint") || q.Get("login_hint") != "me@example.com" {
		t.Errorf("re-sign-in params = %v", q)
	}
	if q.Get("ext_agent_host_id") != host {
		t.Error("host ID changed between sign-ins")
	}
}

func TestChatGPTRefreshRotatesOnceAcrossCallers(t *testing.T) {
	f := newFakeOpenAI(t)
	c := f.client(t)
	if _, err := c.Login(context.Background()); err != nil {
		t.Fatal(err)
	}
	c.Now = func() time.Time { return time.Now().Add(59*time.Minute + 30*time.Second) }

	var wg sync.WaitGroup
	tokens := make([]string, 8)
	for i := range tokens {
		wg.Go(func() {
			tok, err := c.Token(context.Background())
			if err != nil {
				t.Error(err)
			}
			tokens[i] = tok
		})
	}
	wg.Wait()
	if n := f.refreshes.Load(); n != 1 {
		t.Errorf("refreshed %d times, want 1 (rotating tokens must not race)", n)
	}
	for _, tok := range tokens {
		if tok != "at-1" {
			t.Errorf("token = %q, want the refreshed one", tok)
		}
	}
}

func TestChatGPTEndedSessionSignsOut(t *testing.T) {
	f := newFakeOpenAI(t)
	c := f.client(t)
	if _, err := c.Login(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.refreshErr = "invalid_grant"
	c.Now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	if _, err := c.Token(context.Background()); !errors.Is(err, ErrChatGPTSignedOut) {
		t.Fatalf("err = %v", err)
	}
	if _, err := c.loadTokens(); !errors.Is(err, ErrChatGPTSignedOut) {
		t.Error("tokens were kept after the session ended")
	}
}

func TestChatGPTWithoutPlanScopeSavesNothing(t *testing.T) {
	f := newFakeOpenAI(t)
	f.scope = "openid profile email offline_access"
	c := f.client(t)
	if _, err := c.Login(context.Background()); err == nil || !strings.Contains(err.Error(), "plan use was not granted") {
		t.Fatalf("err = %v", err)
	}
	if _, err := c.Token(context.Background()); !errors.Is(err, ErrChatGPTSignedOut) {
		t.Errorf("Token err = %v", err)
	}
}

func TestChatGPTRejectsAnIDTokenForAnotherApp(t *testing.T) {
	f := newFakeOpenAI(t)
	f.audience = "oaiapp_someone_else"
	c := f.client(t)
	if _, err := c.Login(context.Background()); err == nil || !strings.Contains(err.Error(), "could not be verified") {
		t.Fatalf("err = %v", err)
	}
}

func TestChatGPTLogoutRevokesAndKeepsTheRegistration(t *testing.T) {
	f := newFakeOpenAI(t)
	c := f.client(t)
	if _, err := c.Login(context.Background()); err != nil {
		t.Fatal(err)
	}
	revoked, err := c.Logout(context.Background())
	if err != nil || !revoked {
		t.Fatalf("Logout = %v, %v", revoked, err)
	}
	if len(f.revoked) != 1 || f.revoked[0] != "rt-0" {
		t.Errorf("revoked = %v", f.revoked)
	}
	if _, err := c.Token(context.Background()); !errors.Is(err, ErrChatGPTSignedOut) {
		t.Errorf("Token after logout err = %v", err)
	}
	if prof, _ := c.Profile(); prof.ClientID != "oaiapp_test" || prof.HostID == "" {
		t.Errorf("profile lost on logout: %+v", prof)
	}
}

func TestChatGPTCallbackIgnoresForgedState(t *testing.T) {
	out := make(chan chatGPTCallback, 1)
	srv := httptest.NewServer(chatGPTCallbackHandler("right", out))
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/auth/callback?code=x&state=wrong") //nolint:noctx // Test.
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close() //nolint:errcheck,gosec // Test.
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d", resp.StatusCode)
	}
	select {
	case r := <-out:
		t.Errorf("forged callback consumed the attempt: %+v", r)
	default:
	}
}

func TestChatGPTTokensSplitBetweenKeychainAndFile(t *testing.T) {
	f := newFakeOpenAI(t)
	c := f.client(t)
	if _, err := c.Login(context.Background()); err != nil {
		t.Fatal(err)
	}
	if rt, err := keyring.Get(keychainService, keychainEntry); err != nil || rt != "rt-0" {
		t.Errorf("keychain refresh token = %q, %v", rt, err)
	}
	b, err := os.ReadFile(filepath.Join(c.Dir, tokensFile))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "rt-0") {
		t.Error("refresh token also written to the file")
	}
	if fi, _ := os.Stat(filepath.Join(c.Dir, tokensFile)); fi.Mode().Perm() != 0o600 {
		t.Errorf("token file mode = %v", fi.Mode().Perm())
	}
}

func TestChatGPTRefreshTokenFallsBackToTheFile(t *testing.T) {
	f := newFakeOpenAI(t)
	c := f.client(t)
	keyring.MockInitWithError(keyring.ErrSetDataTooBig)
	t.Cleanup(keyring.MockInit)
	if _, err := c.Login(context.Background()); err != nil {
		t.Fatal(err)
	}
	if tok, err := c.Token(context.Background()); err != nil || tok != "at-0" {
		t.Errorf("Token = %q, %v", tok, err)
	}
	if got, err := c.loadTokens(); err != nil || got.RefreshToken != "rt-0" {
		t.Errorf("loaded = %+v, %v", got, err)
	}
}
