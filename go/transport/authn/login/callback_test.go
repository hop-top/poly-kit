package login_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/transport/authn"
	"hop.top/kit/go/transport/authn/login"
)

// browser follows redirects the way a browser does, keeping cookies, and
// stops at the first response that is not part of the sign-in itself.
func browser(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	return &http.Client{Jar: jar}
}

// signIn runs one whole sign-in against a, from the authorize route to the
// callback's answer, returning its final status and body.
func signIn(t *testing.T, a *app, query string) (int, string) {
	t.Helper()
	resp, err := browser(t).Get(a.URL + "/oauth/login/authorize" + query)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(body)
}

func TestCallback_MapsIDTokenToClaims(t *testing.T) {
	a := newApp(t, nil)
	status, _ := signIn(t, a, "?return_to="+url.QueryEscape("/dashboard"))
	assert.Equal(t, http.StatusNotFound, status, "the browser ends up on the return URL, which this test app does not serve")

	ids := a.signedIn()
	require.Len(t, ids, 1)
	c := ids[0].Claims
	assert.Equal(t, "user-1", c.Subject)
	assert.Equal(t, "acme", c.Tenant)
	assert.Equal(t, []string{"read", "write"}, c.Scopes)
	assert.Equal(t, authn.MethodSession, c.Method)
	assert.Equal(t, a.idp.Issuer(), c.Issuer)
	assert.Equal(t, a.idp.ClientID, c.AuthorizedParty)
	assert.NotEmpty(t, c.ID, "jti")
	assert.Empty(t, c.KeyID)
	assert.Empty(t, c.Actor)
	assert.Equal(t, "/dashboard", ids[0].ReturnURL)
	assert.Equal(t, 1, a.idp.TokenRequests())
}

func TestCallback_ClaimNamesFollowConfig(t *testing.T) {
	a := newApp(t, func(c *login.Config) {
		c.Verify.SubjectClaim, c.Verify.TenantClaim = "oid", "tid"
	})
	a.idp.SetClaims(func(c map[string]any) { c["oid"], c["tid"] = "oid-9", "tenant-9" })
	signIn(t, a, "")
	ids := a.signedIn()
	require.Len(t, ids, 1)
	assert.Equal(t, "oid-9", ids[0].Claims.Subject)
	assert.Equal(t, "tenant-9", ids[0].Claims.Tenant)
}

// refused asserts a sign-in ended in the fixed refusal and no identity
// reached the host.
func refused(t *testing.T, a *app, status int, code string, secrets ...string) {
	t.Helper()
	got, body := signIn(t, a, "")
	assert.Equal(t, status, got, body)
	assert.Contains(t, body, code)
	assert.Empty(t, a.signedIn(), "a refused sign-in yields no identity")
	for _, s := range secrets {
		assert.NotContains(t, body, s)
	}
}

func TestCallback_RefusesNonceMismatch(t *testing.T) {
	a := newApp(t, nil)
	a.idp.SetClaims(func(c map[string]any) { c["nonce"] = "another-browsers-nonce" })
	refused(t, a, http.StatusUnauthorized, "invalid_nonce", "another-browsers-nonce")
}

func TestCallback_RefusesMissingNonce(t *testing.T) {
	a := newApp(t, nil)
	a.idp.SetClaims(func(c map[string]any) { delete(c, "nonce") })
	refused(t, a, http.StatusUnauthorized, "invalid_nonce")
}

func TestCallback_RefusesWhatTheVerifierRefuses(t *testing.T) {
	for name, mod := range map[string]func(map[string]any){
		"another audience": func(c map[string]any) { c["aud"] = "someone-elses-client" },
		"another issuer":   func(c map[string]any) { c["iss"] = "https://evil.example" },
		"expired":          func(c map[string]any) { c["exp"] = time.Now().Add(-time.Hour).Unix() },
		"no expiry":        func(c map[string]any) { delete(c, "exp") },
		"no subject":       func(c map[string]any) { delete(c, "sub") },
		"several audiences, not for this client": func(c map[string]any) {
			c["aud"] = []string{"client-1", "other"}
			c["azp"] = "other"
		},
	} {
		a := newApp(t, nil)
		a.idp.SetClaims(mod)
		got, body := signIn(t, a, "")
		assert.Equal(t, http.StatusUnauthorized, got, name)
		assert.Contains(t, body, "invalid_id_token", name)
		assert.Empty(t, a.signedIn(), name)
	}
}

func TestCallback_AcceptsSeveralAudiencesWhenIssuedToThisClient(t *testing.T) {
	a := newApp(t, nil)
	a.idp.SetClaims(func(c map[string]any) { c["aud"] = []string{"client-1", "other"} })
	signIn(t, a, "")
	assert.Len(t, a.signedIn(), 1)
}

func TestCallback_RefusesUnknownTenant(t *testing.T) {
	a := newApp(t, func(c *login.Config) { c.Tenants = []string{"globex", "initech"} })
	refused(t, a, http.StatusForbidden, "tenant_not_allowed", "acme")

	b := newApp(t, func(c *login.Config) { c.Tenants = []string{"acme"} })
	b.idp.SetClaims(func(c map[string]any) { delete(c, "tenant") })
	refused(t, b, http.StatusForbidden, "tenant_not_allowed")

	ok := newApp(t, func(c *login.Config) { c.Tenants = []string{"globex", "acme"} })
	signIn(t, ok, "")
	assert.Len(t, ok.signedIn(), 1)
}

func TestCallback_RefusesReplayedCode(t *testing.T) {
	a := newApp(t, nil)

	// Sign-in one completes; keep the callback URL the provider sent the
	// browser to: it carries a code the provider has now spent.
	var spent string
	jar := browser(t)
	jar.CheckRedirect = func(req *http.Request, _ []*http.Request) error {
		if strings.HasSuffix(req.URL.Path, "/oauth/login/callback") {
			spent = req.URL.Query().Get("code")
		}
		return nil
	}
	resp, err := jar.Get(a.URL + "/oauth/login/authorize")
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.NotEmpty(t, spent)
	require.Len(t, a.signedIn(), 1)

	// Sign-in two is a fresh browser with a fresh state; it replays the
	// spent code in the callback.
	two := noFollow()
	resp, err = two.Get(a.URL + "/oauth/login/authorize")
	require.NoError(t, err)
	_ = resp.Body.Close()
	state := mustQuery(t, resp.Header.Get("Location"), "state")
	req, err := http.NewRequest(http.MethodGet,
		a.URL+"/oauth/login/callback?code="+url.QueryEscape(spent)+"&state="+url.QueryEscape(state), nil)
	require.NoError(t, err)
	for _, c := range resp.Cookies() {
		req.AddCookie(c)
	}
	got, err := two.Do(req)
	require.NoError(t, err)
	defer func() { _ = got.Body.Close() }()
	body, _ := io.ReadAll(got.Body)
	assert.Equal(t, http.StatusBadRequest, got.StatusCode)
	assert.Contains(t, string(body), "exchange_failed")
	assert.NotContains(t, string(body), spent)
	assert.Len(t, a.signedIn(), 1, "the replay produced no second identity")
}

func TestCallback_KeySetUnavailable(t *testing.T) {
	a := newApp(t, nil)
	a.idp.KeysDown = true
	refused(t, a, http.StatusServiceUnavailable, "unavailable")
}

func TestCallback_NoIDTokenInTheResponse(t *testing.T) {
	a := newApp(t, nil)
	a.idp.OmitIDToken = true
	got, body := signIn(t, a, "")
	assert.Equal(t, http.StatusBadGateway, got)
	assert.Contains(t, body, "exchange_failed")
	assert.Empty(t, a.signedIn())
}

func TestCallback_ProviderDenial(t *testing.T) {
	a := newApp(t, nil)
	a.idp.Deny = true
	got, body := signIn(t, a, "")
	assert.Equal(t, http.StatusBadRequest, got)
	assert.Contains(t, body, "provider_error:access_denied")
	assert.Empty(t, a.signedIn())
}

func TestCallback_HostFailureShowsNothingOfTheToken(t *testing.T) {
	var token string
	b := newApp(t, func(c *login.Config) {
		c.OnLogin = func(http.ResponseWriter, *http.Request, login.Identity) error { return io.ErrUnexpectedEOF }
	})
	b.idp.SetClaims(func(c map[string]any) { token = c["jti"].(string) })
	got, body := signIn(t, b, "")
	assert.Equal(t, http.StatusInternalServerError, got)
	assert.Contains(t, body, "internal_error")
	assert.False(t, strings.Contains(body, token) && token != "")
	assert.NotContains(t, body, io.ErrUnexpectedEOF.Error())
}

func TestCallback_ErrorRedirect(t *testing.T) {
	a := newApp(t, func(c *login.Config) { c.ErrorRedirect = "/login-failed" })
	a.idp.SetClaims(func(c map[string]any) { c["nonce"] = "x" })
	resp, err := browser(t).Get(a.URL + "/oauth/login/authorize")
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, "/login-failed", resp.Request.URL.Path)
	assert.Equal(t, "invalid_nonce", resp.Request.URL.Query().Get("error"))
}

func mustQuery(t *testing.T, rawURL, key string) string {
	t.Helper()
	u, err := url.Parse(rawURL)
	require.NoError(t, err)
	return u.Query().Get(key)
}

func TestCallback_UsesTheSharedVerifier(t *testing.T) {
	var asked int
	a := newApp(t, func(c *login.Config) {
		v, err := authn.NewOIDC(c.Issuer, authn.Remote{}, authn.Options{
			Audience: []string{c.ClientID},
			Check: func(context.Context, *authn.Token) error {
				asked++
				return errors.New("revoked")
			},
		})
		require.NoError(t, err)
		c.Verifier = v
	})
	got, body := signIn(t, a, "")
	assert.Equal(t, http.StatusUnauthorized, got, body)
	assert.Contains(t, body, "invalid_id_token")
	assert.Equal(t, 1, asked, "the supplied verifier, with its revocation check, judged the token")
	assert.Empty(t, a.signedIn())
}
