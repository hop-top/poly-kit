package login_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/transport/api"
	"hop.top/kit/go/transport/authn/login"
	"hop.top/kit/go/transport/authn/login/logintest"
	"hop.top/kit/go/transport/cmdsurface"
)

// app is a host application with the sign-in routes mounted, next to a
// fake identity provider that accepts its callback.
type app struct {
	*httptest.Server
	idp    *logintest.IdP
	states cmdsurface.PKCEDataStore

	mu     sync.Mutex
	logins []login.Identity
}

// signedIn returns the identities OnLogin has received.
func (a *app) signedIn() []login.Identity {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]login.Identity(nil), a.logins...)
}

func newApp(t *testing.T, mod func(*login.Config)) *app {
	t.Helper()
	return newAppStates(t, cmdsurface.NewInMemoryPKCEStateStore(), mod)
}

// newAppStates is newApp over the given sign-in state store.
func newAppStates(t *testing.T, states cmdsurface.PKCEDataStore, mod func(*login.Config)) *app {
	t.Helper()
	a := &app{idp: logintest.New(t), states: states}
	router := api.NewRouter()
	a.Server = httptest.NewServer(router)
	t.Cleanup(a.Close)
	a.idp.RedirectURIs = []string{a.URL + "/oauth/login/callback"}
	cfg := login.Config{
		Issuer: a.idp.Issuer(), ClientID: a.idp.ClientID, RedirectURL: a.URL + "/oauth/login/callback",
		Scopes: []string{"profile"}, ReturnOrigins: []string{"https://app.example.com"},
		OnLogin: func(w http.ResponseWriter, r *http.Request, id login.Identity) error {
			a.mu.Lock()
			a.logins = append(a.logins, id)
			a.mu.Unlock()
			to := id.ReturnURL
			if to == "" {
				to = "/"
			}
			http.Redirect(w, r, to, http.StatusFound)
			return nil
		},
	}
	if mod != nil {
		mod(&cfg)
	}
	require.NoError(t, login.Mount(router, cfg, a.states))
	return a
}

// noFollow is a browser that shows each redirect.
func noFollow() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func TestStart_RedirectsToProviderWithPKCEAndNonce(t *testing.T) {
	a := newApp(t, nil)
	resp, err := noFollow().Get(a.URL + "/oauth/login/authorize?return_to=" + url.QueryEscape("/dashboard"))
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusFound, resp.StatusCode)

	loc, err := url.Parse(resp.Header.Get("Location"))
	require.NoError(t, err)
	assert.Equal(t, a.idp.AuthorizeURL(), loc.Scheme+"://"+loc.Host+loc.Path)
	q := loc.Query()
	assert.Equal(t, "code", q.Get("response_type"))
	assert.Equal(t, a.idp.ClientID, q.Get("client_id"))
	assert.Equal(t, a.URL+"/oauth/login/callback", q.Get("redirect_uri"))
	assert.Equal(t, "S256", q.Get("code_challenge_method"))
	assert.NotEmpty(t, q.Get("code_challenge"))
	assert.NotEmpty(t, q.Get("state"))
	assert.GreaterOrEqual(t, len(q.Get("nonce")), 32)
	assert.ElementsMatch(t, []string{"openid", "profile"}, strings.Fields(q.Get("scope")), "openid is always asked for")
	assert.NotEmpty(t, resp.Cookies(), "the state is bound to this browser")
	for _, c := range resp.Cookies() {
		assert.True(t, c.HttpOnly, c.Name)
		assert.Equal(t, http.SameSiteLaxMode, c.SameSite, c.Name)
	}
}

func TestStart_ProviderAcceptsTheRequest(t *testing.T) {
	// The fake provider refuses a request without S256 PKCE, a registered
	// redirect_uri or the right client: its redirect back is the proof.
	a := newApp(t, nil)
	resp, err := noFollow().Get(a.URL + "/oauth/login/authorize")
	require.NoError(t, err)
	_ = resp.Body.Close()

	resp, err = noFollow().Get(resp.Header.Get("Location"))
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusFound, resp.StatusCode)
	back, err := url.Parse(resp.Header.Get("Location"))
	require.NoError(t, err)
	assert.Equal(t, "/oauth/login/callback", back.Path)
	assert.NotEmpty(t, back.Query().Get("code"))
	assert.NotEmpty(t, back.Query().Get("state"))
}

func TestStart_RefusesOpenRedirectTargets(t *testing.T) {
	a := newApp(t, nil)
	for _, bad := range []string{
		"//evil.example/x", "https://evil.example/", "/\\evil.example",
		"https://app.example.com@evil.example/", "javascript:alert(1)",
	} {
		resp, err := noFollow().Get(a.URL + "/oauth/login/authorize?return_to=" + url.QueryEscape(bad))
		require.NoError(t, err)
		_ = resp.Body.Close()
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, bad)
		assert.Empty(t, resp.Header.Get("Location"), bad)
		assert.Empty(t, resp.Cookies(), bad)
	}
	assert.Empty(t, a.idp.AuthorizeRequests())
}

func TestStart_AcceptsAllowedReturnOrigin(t *testing.T) {
	a := newApp(t, nil)
	resp, err := noFollow().Get(a.URL + "/oauth/login/authorize?return_to=" + url.QueryEscape("https://app.example.com/x"))
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusFound, resp.StatusCode)
}

func TestStart_DiscoversEndpointsLazilyAndOnce(t *testing.T) {
	a := newApp(t, nil)
	assert.Zero(t, a.idp.DiscoveryRequests(), "nothing is fetched at mount")
	for range 3 {
		resp, err := noFollow().Get(a.URL + "/oauth/login/authorize")
		require.NoError(t, err)
		_ = resp.Body.Close()
		require.Equal(t, http.StatusFound, resp.StatusCode)
	}
	assert.Equal(t, 1, a.idp.DiscoveryRequests())
}

func TestStart_DiscoveryNamingAnotherIssuerIsRefused(t *testing.T) {
	// A discovery document that names another issuer is another
	// provider's (OpenID Connect Discovery section 4.3): its endpoints
	// are not followed.
	a := newApp(t, nil)
	a.idp.DiscoveryIssuer = "https://other.example"
	resp, err := noFollow().Get(a.URL + "/oauth/login/authorize")
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusBadGateway, resp.StatusCode)
	assert.Empty(t, resp.Header.Get("Location"))
	assert.Empty(t, a.idp.AuthorizeRequests())
}

func TestConfig_Refusals(t *testing.T) {
	idp := logintest.New(t)
	good := login.Config{
		Issuer: idp.Issuer(), ClientID: "c", RedirectURL: "https://app.example.com/oauth/login/callback",
		OnLogin: func(http.ResponseWriter, *http.Request, login.Identity) error { return nil },
	}
	for name, mod := range map[string]func(*login.Config){
		"plain http issuer off loopback": func(c *login.Config) { c.Issuer = "http://idp.example.com" },
		"no issuer":                      func(c *login.Config) { c.Issuer = "" },
		"no client id":                   func(c *login.Config) { c.ClientID = "" },
		"nothing receives the identity":  func(c *login.Config) { c.OnLogin = nil },
		"relative redirect":              func(c *login.Config) { c.RedirectURL = "/oauth/login/callback" },
		"origin with a path":             func(c *login.Config) { c.ReturnOrigins = []string{"https://app.example.com/app"} },
		"origin with no scheme":          func(c *login.Config) { c.ReturnOrigins = []string{"app.example.com"} },
	} {
		c := good
		mod(&c)
		err := login.Mount(api.NewRouter(), c, cmdsurface.NewInMemoryPKCEStateStore())
		assert.Error(t, err, name)
	}
	require.NoError(t, login.Mount(api.NewRouter(), good, cmdsurface.NewInMemoryPKCEStateStore()))
}

func TestConfig_RoutesAreWhatMountRegisters(t *testing.T) {
	a := newApp(t, nil)
	cfg := login.Config{Prefix: "/auth/", Name: "sso"}
	assert.Equal(t, []login.Route{
		{Method: http.MethodGet, Path: "/auth/sso/authorize"}, {Method: http.MethodGet, Path: "/auth/sso/callback"},
	}, cfg.Routes())
	cfg.Sessions = &login.Sessions{}
	assert.Len(t, cfg.Routes(), 4)
	assert.Contains(t, cfg.Routes(), login.Route{Method: http.MethodPost, Path: "/auth/sso/logout"})

	// The default routes answer where Routes says.
	for _, r := range (login.Config{}).Routes() {
		req, err := http.NewRequest(r.Method, a.URL+r.Path, nil)
		require.NoError(t, err)
		resp, err := noFollow().Do(req)
		require.NoError(t, err)
		_ = resp.Body.Close()
		assert.NotEqual(t, http.StatusNotFound, resp.StatusCode, r.Path)
	}
}
