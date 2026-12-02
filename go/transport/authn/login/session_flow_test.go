package login_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"

	"github.com/alexedwards/scs/v2/memstore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/transport/authn/login"
)

// sessionApp is an app whose sign-in starts sessions.
// count is how many sessions the memory store holds.
func count(m *memstore.MemStore) int {
	all, _ := m.All()
	return len(all)
}

func sessionApp(t *testing.T) (*app, *login.Sessions, *memstore.MemStore) {
	t.Helper()
	store := login.NewMemorySessionStore()
	sessions, err := login.NewSessions(login.SessionConfig{Store: store})
	require.NoError(t, err)
	a := newApp(t, func(c *login.Config) {
		c.OnLogin = nil
		c.Sessions = sessions
	})
	return a, sessions, store
}

// signedInBrowser signs a browser in and returns it with the app's cookie.
func signedInBrowser(t *testing.T, a *app, s *login.Sessions) (*http.Client, *http.Cookie) {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	c := &http.Client{Jar: jar, CheckRedirect: func(req *http.Request, _ []*http.Request) error {
		if !strings.HasPrefix(req.URL.String(), a.URL) && !strings.HasPrefix(req.URL.String(), a.idp.URL) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	resp, err := c.Get(a.URL + "/oauth/login/authorize")
	require.NoError(t, err)
	_ = resp.Body.Close()
	u, _ := url.Parse(a.URL)
	for _, ck := range jar.Cookies(u) {
		if ck.Name == s.CookieName() {
			return c, ck
		}
	}
	t.Fatal("no session cookie after sign-in")
	return nil, nil
}

func do(t *testing.T, c *http.Client, method, u string, hdr map[string]string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(method, u, nil)
	require.NoError(t, err)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := c.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func TestSessionFlow_SignInSetsACookieAndASession(t *testing.T) {
	a, s, store := sessionApp(t)
	c, _ := signedInBrowser(t, a, s)
	assert.Equal(t, 1, count(store))

	resp, body := do(t, c, http.MethodGet, a.URL+"/oauth/login/session", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, body)
	assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
	var info struct {
		Sub       string   `json:"sub"`
		Tenant    string   `json:"tenant"`
		CSRFToken string   `json:"csrf_token"`
		Scopes    []string `json:"scopes"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &info))
	assert.Equal(t, "user-1", info.Sub)
	assert.Equal(t, "acme", info.Tenant)
	assert.Equal(t, []string{"read", "write"}, info.Scopes)
	assert.NotEmpty(t, info.CSRFToken)
}

func TestSessionFlow_SetCookieAttributes(t *testing.T) {
	a, _, _ := sessionApp(t)
	// Drive the callback by hand to see the raw Set-Cookie.
	jar, _ := cookiejar.New(nil)
	var raw *http.Response
	c := &http.Client{Jar: jar}
	c.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		resp, err := http.DefaultTransport.RoundTrip(req)
		if err == nil && strings.HasSuffix(req.URL.Path, "/oauth/login/callback") {
			raw = resp
		}
		return resp, err
	})
	resp, err := c.Get(a.URL + "/oauth/login/authorize")
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.NotNil(t, raw)
	var found bool
	for _, ck := range raw.Cookies() {
		if ck.Name == "session" {
			found = true
			assert.True(t, ck.HttpOnly)
			assert.Equal(t, http.SameSiteLaxMode, ck.SameSite)
			assert.Equal(t, "/", ck.Path)
			assert.Len(t, ck.Value, 43)
		}
	}
	assert.True(t, found)
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSessionFlow_FixationPlantedCookieIsDead(t *testing.T) {
	a, s, store := sessionApp(t)
	planted := strings.Repeat("P", 43)
	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse(a.URL)
	jar.SetCookies(u, []*http.Cookie{{Name: s.CookieName(), Value: planted, Path: "/"}})
	c := &http.Client{Jar: jar}
	resp, err := c.Get(a.URL + "/oauth/login/authorize")
	require.NoError(t, err)
	_ = resp.Body.Close()

	var got string
	for _, ck := range jar.Cookies(u) {
		if ck.Name == s.CookieName() {
			got = ck.Value
		}
	}
	require.NotEmpty(t, got)
	assert.NotEqual(t, planted, got, "sign-in issues a fresh id; it never adopts the one the browser came with")
	assert.Equal(t, 1, count(store))
	_, err = s.Lookup(t.Context(), planted)
	assert.ErrorIs(t, err, login.ErrInvalidSession)
}

func TestSessionFlow_SigningInAgainEndsThePreviousSession(t *testing.T) {
	a, s, store := sessionApp(t)
	c, first := signedInBrowser(t, a, s)
	require.Equal(t, 1, count(store))

	resp, err := c.Get(a.URL + "/oauth/login/authorize") // same browser, signs in again
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, 1, count(store), "the first session was ended, not left behind")
	_, err = s.Lookup(t.Context(), first.Value)
	assert.ErrorIs(t, err, login.ErrInvalidSession)
}

func TestSessionFlow_LogoutDeletesServerState(t *testing.T) {
	a, s, store := sessionApp(t)
	c, ck := signedInBrowser(t, a, s)

	// Without the CSRF token the logout is refused and the session lives.
	resp, body := do(t, c, http.MethodPost, a.URL+"/oauth/login/logout", nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, body)
	assert.Contains(t, body, "csrf_required")
	assert.Equal(t, 1, count(store))

	_, info := do(t, c, http.MethodGet, a.URL+"/oauth/login/session", nil)
	var si struct {
		CSRF string `json:"csrf_token"`
	}
	require.NoError(t, json.Unmarshal([]byte(info), &si))

	resp, body = do(t, c, http.MethodPost, a.URL+"/oauth/login/logout", map[string]string{login.CSRFHeader: si.CSRF})
	assert.Equal(t, http.StatusNoContent, resp.StatusCode, body)
	assert.Equal(t, 0, count(store))
	var cleared bool
	for _, sc := range resp.Cookies() {
		cleared = cleared || (sc.Name == s.CookieName() && sc.MaxAge < 0)
	}
	assert.True(t, cleared, "the browser is told to drop the cookie")

	// A browser that kept the cookie anyway gets nothing from it.
	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse(a.URL)
	jar.SetCookies(u, []*http.Cookie{ck})
	resp, _ = do(t, &http.Client{Jar: jar}, http.MethodGet, a.URL+"/oauth/login/session", nil)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestSessionFlow_LogoutWithNoSessionIsQuiet(t *testing.T) {
	a, _, _ := sessionApp(t)
	resp, _ := do(t, &http.Client{}, http.MethodPost, a.URL+"/oauth/login/logout", nil)
	assert.Equal(t, http.StatusNoContent, resp.StatusCode)
	resp, _ = do(t, &http.Client{}, http.MethodGet, a.URL+"/oauth/login/session", nil)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestSessionFlow_NoSessionRoutesWithoutSessions(t *testing.T) {
	a := newApp(t, nil)
	resp, _ := do(t, &http.Client{}, http.MethodGet, a.URL+"/oauth/login/session", nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestSessionFlow_ReturnURLAfterSignIn(t *testing.T) {
	a, _, _ := sessionApp(t)
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar, CheckRedirect: func(req *http.Request, _ []*http.Request) error {
		if req.URL.Path == "/dashboard" {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	resp, err := c.Get(a.URL + "/oauth/login/authorize?return_to=" + url.QueryEscape("/dashboard"))
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusFound, resp.StatusCode)
	assert.Equal(t, "/dashboard", resp.Header.Get("Location"))
}
