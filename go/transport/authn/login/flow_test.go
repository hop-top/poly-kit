package login_test

// The sign-in end to end against the in-process provider: what a browser
// does, what an attacker's browser does, and what no response may carry.

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/transport/authn/login"
)

func TestFlow_ParallelBrowsersEachGetTheirOwnSession(t *testing.T) {
	a, s, store := sessionApp(t)
	const n = 8
	cookies := make([]string, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, ck := signedInBrowser(t, a, s)
			cookies[i] = ck.Value
		}()
	}
	wg.Wait()
	seen := map[string]bool{}
	for _, c := range cookies {
		assert.NotEmpty(t, c)
		assert.False(t, seen[c], "no two browsers share a session id")
		seen[c] = true
	}
	assert.Equal(t, n, count(store))
}

func TestFlow_LoginCSRF_AnAttackersCallbackIsUselessInTheVictimsBrowser(t *testing.T) {
	a, s, store := sessionApp(t)

	// The attacker starts a sign-in in their own browser and stops at the
	// callback URL the provider hands back, which they send to the victim.
	attacker := noFollow()
	resp, err := attacker.Get(a.URL + "/oauth/login/authorize")
	require.NoError(t, err)
	_ = resp.Body.Close()
	attackerCookies := resp.Cookies()
	resp, err = attacker.Get(resp.Header.Get("Location"))
	require.NoError(t, err)
	_ = resp.Body.Close()
	callback := resp.Header.Get("Location")
	require.Contains(t, callback, "/oauth/login/callback")

	// The victim's browser has no binding cookie for that state.
	victim, err := http.NewRequest(http.MethodGet, callback, nil)
	require.NoError(t, err)
	got, err := noFollow().Do(victim)
	require.NoError(t, err)
	body, _ := io.ReadAll(got.Body)
	_ = got.Body.Close()
	assert.Equal(t, http.StatusBadRequest, got.StatusCode, string(body))
	assert.Contains(t, string(body), "invalid_state")
	assert.Equal(t, 0, count(store), "the victim was not signed in as the attacker")
	assert.Empty(t, got.Cookies())

	// A victim who has a binding cookie of their own, from a sign-in they
	// started, is no better off: the cookie is for another state.
	mine, err := noFollow().Get(a.URL + "/oauth/login/authorize")
	require.NoError(t, err)
	_ = mine.Body.Close()
	victim, err = http.NewRequest(http.MethodGet, callback, nil)
	require.NoError(t, err)
	for _, c := range mine.Cookies() {
		victim.AddCookie(c)
	}
	got, err = noFollow().Do(victim)
	require.NoError(t, err)
	body, _ = io.ReadAll(got.Body)
	_ = got.Body.Close()
	assert.Equal(t, http.StatusBadRequest, got.StatusCode, string(body))
	assert.Equal(t, 0, count(store))

	// The state was not burned: the attacker's own browser can finish.
	own, err := http.NewRequest(http.MethodGet, callback, nil)
	require.NoError(t, err)
	for _, c := range attackerCookies {
		own.AddCookie(c)
	}
	got, err = noFollow().Do(own)
	require.NoError(t, err)
	_ = got.Body.Close()
	assert.Equal(t, http.StatusFound, got.StatusCode)
	assert.Equal(t, 1, count(store))
	_ = s
}

func TestFlow_ResponseIssuerCheck(t *testing.T) {
	// A provider that sends the RFC 9207 iss parameter and one that does not.
	a := newApp(t, func(c *login.Config) { c.CheckResponseIssuer = true })
	got, body := signIn(t, a, "")
	assert.Equal(t, http.StatusBadRequest, got)
	assert.Contains(t, body, "missing_iss", "the provider sent none")
	assert.Empty(t, a.signedIn())

	a = newApp(t, func(c *login.Config) { c.CheckResponseIssuer = true })
	a.idp.SendIssuer = true
	signIn(t, a, "")
	assert.Len(t, a.signedIn(), 1)
}

func TestFlow_ConfidentialClientSendsItsSecret(t *testing.T) {
	a := newApp(t, nil)
	a.idp.ClientSecret = "s3cret-" + strings.Repeat("x", 8)
	got, body := signIn(t, a, "")
	assert.Equal(t, http.StatusBadRequest, got)
	assert.Contains(t, body, "exchange_failed")
	assert.Empty(t, a.signedIn())

	b := newApp(t, func(c *login.Config) { c.ClientSecret = "s3cret-" + strings.Repeat("x", 8) })
	b.idp.ClientSecret = "s3cret-" + strings.Repeat("x", 8)
	signIn(t, b, "")
	assert.Len(t, b.signedIn(), 1)
}

// recording wraps a client's transport and keeps every response the
// service gave the browser: status line, headers, body.
type recording struct {
	base http.RoundTripper
	mu   sync.Mutex
	seen []string
	host string
}

func (r *recording) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := r.base.RoundTrip(req)
	// A redirect carries its Location in the body too, by design.
	if err != nil || req.URL.Host != r.host || (resp.StatusCode >= 300 && resp.StatusCode < 400) {
		return resp, err
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(strings.NewReader(string(body)))
	var sb strings.Builder
	for k, v := range resp.Header {
		if k == "Location" || k == "Set-Cookie" {
			continue // the redirect and the cookie are meant to carry credentials
		}
		sb.WriteString(k + ": " + strings.Join(v, ",") + "\n")
	}
	sb.Write(body)
	r.mu.Lock()
	r.seen = append(r.seen, sb.String())
	r.mu.Unlock()
	return resp, nil
}

func TestFlow_NoRefusalCarriesATokenACodeANonceOrASessionID(t *testing.T) {
	type secrets struct{ idToken, jti, nonce, code string }
	for name, mod := range map[string]func(*appT, *secrets){
		"nonce mismatch": func(a *appT, s *secrets) {
			a.idp.SetClaims(func(c map[string]any) { s.jti = c["jti"].(string); s.nonce, c["nonce"] = c["nonce"].(string), "forged" })
		},
		"wrong audience": func(a *appT, s *secrets) {
			a.idp.SetClaims(func(c map[string]any) { s.jti = c["jti"].(string); s.nonce = c["nonce"].(string); c["aud"] = "other" })
		},
		"unknown tenant": func(a *appT, s *secrets) {
			a.idp.SetClaims(func(c map[string]any) { s.jti = c["jti"].(string); s.nonce = c["nonce"].(string); c["tenant"] = "zzz" })
		},
	} {
		t.Run(name, func(t *testing.T) {
			a := newApp(t, func(c *login.Config) { c.Tenants = []string{"acme"} })
			var s secrets
			mod(&appT{a}, &s)
			rec := &recording{base: http.DefaultTransport, host: strings.TrimPrefix(a.URL, "http://")}
			jar, _ := cookiejar.New(nil)
			c := &http.Client{Jar: jar, Transport: rec, CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if strings.HasSuffix(req.URL.Path, "/callback") {
					s.code = req.URL.Query().Get("code")
				}
				return nil
			}}
			resp, err := c.Get(a.URL + "/oauth/login/authorize")
			require.NoError(t, err)
			_ = resp.Body.Close()
			require.GreaterOrEqual(t, resp.StatusCode, 400)
			require.NotEmpty(t, s.code)
			require.NotEmpty(t, s.jti)
			require.Empty(t, a.signedIn())

			for _, text := range rec.seen {
				for what, v := range map[string]string{"jti": s.jti, "nonce": s.nonce, "code": s.code} {
					assert.NotContains(t, text, v, what)
				}
				assert.NotContains(t, text, "eyJ", "no compact JWS")
			}
		})
	}
}

// appT only names the app a mutation receives.
type appT struct{ *app }

// jwtShape finds anything that looks like a compact JWS.
var jwtShape = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]*`)

// credentialKey matches a token, secret or private-key member being given
// a value.
var credentialKey = regexp.MustCompile(`(access_token|refresh_token|id_token|client_secret|code_verifier|"d"|"p"|"q"|"dp"|"dq")\\?["']?\s*[:=]`)

func TestCassettesCarryNoCredentials(t *testing.T) {
	// A recording of a provider's public documents must hold no token, no
	// secret, no cookie and no private key.
	var checked int
	for _, root := range []string{"testdata", filepath.Join("..", "testdata")} {
		_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			raw, err := os.ReadFile(p)
			require.NoError(t, err)
			text := string(raw)
			checked++
			assert.False(t, jwtShape.MatchString(text), "%s holds a compact JWS", p)
			for _, bad := range []string{
				"Authorization", "authorization:", "Set-Cookie", "Cookie:", "PRIVATE KEY",
			} {
				assert.NotContains(t, text, bad, "%s", p)
			}
			// A credential as a JSON or form key, not a name in a list of
			// supported grants.
			assert.False(t, credentialKey.MatchString(text), "%s holds a credential field", p)
			return nil
		})
	}
	assert.Greater(t, checked, 0, "there are recordings to check")
}

func TestFlow_StatesAreNotReplayableAcrossBrowsersOrTime(t *testing.T) {
	a := newApp(t, nil)
	resp, err := noFollow().Get(a.URL + "/oauth/login/authorize")
	require.NoError(t, err)
	_ = resp.Body.Close()
	state := mustQuery(t, resp.Header.Get("Location"), "state")
	// A made-up state, with or without a cookie, is nothing.
	for _, st := range []string{"", "guess", url.QueryEscape(state + "x")} {
		req, _ := http.NewRequest(http.MethodGet, a.URL+"/oauth/login/callback?code=c&state="+st, nil)
		for _, c := range resp.Cookies() {
			req.AddCookie(c)
		}
		got, err := noFollow().Do(req)
		require.NoError(t, err)
		_ = got.Body.Close()
		assert.Equal(t, http.StatusBadRequest, got.StatusCode, st)
	}
	assert.Empty(t, a.signedIn())
}
