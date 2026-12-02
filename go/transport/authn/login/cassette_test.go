package login_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/transport/api"
	"hop.top/kit/go/transport/authn/login"
	"hop.top/kit/go/transport/authn/login/logintest"
	"hop.top/kit/go/transport/cmdsurface"
)

// The replayable half of a sign-in against real providers: their discovery
// documents. Re-record with
//
//	XRR_MODE=record go test ./transport/authn/login/ -run Cassette
//
// An authorization code is single use and bound to its PKCE verifier, so
// the exchange is never replayed from a recording; it runs against the fake
// provider (flow_test.go).
func TestCassette_DiscoveryAgainstRealProviders(t *testing.T) {
	for _, p := range []struct {
		name, issuer, authPrefix string
	}{
		{"google", "https://accounts.google.com", "https://accounts.google.com/o/oauth2/v2/auth"},
		{"entra", "https://login.microsoftonline.com/9188040d-6c67-4c5b-b112-36a304b66dad/v2.0",
			"https://login.microsoftonline.com/9188040d-6c67-4c5b-b112-36a304b66dad/oauth2/v2.0/authorize"},
	} {
		t.Run(p.name, func(t *testing.T) {
			router := api.NewRouter()
			srv := httptest.NewServer(router)
			t.Cleanup(srv.Close)
			require.NoError(t, login.Mount(router, login.Config{
				Issuer: p.issuer, ClientID: "kit-test", RedirectURL: srv.URL + "/oauth/login/callback",
				HTTPClient: logintest.CassetteClient(t, filepath.Join("testdata", "cassettes", p.name)),
				OnLogin:    func(http.ResponseWriter, *http.Request, login.Identity) error { return nil },
			}, cmdsurface.NewInMemoryPKCEStateStore()))

			resp, err := noFollow().Get(srv.URL + "/oauth/login/authorize")
			require.NoError(t, err)
			_ = resp.Body.Close()
			require.Equal(t, http.StatusFound, resp.StatusCode)
			loc, err := url.Parse(resp.Header.Get("Location"))
			require.NoError(t, err)
			assert.Equal(t, p.authPrefix, loc.Scheme+"://"+loc.Host+loc.Path,
				"the real provider's authorization endpoint, read from its discovery document")
			assert.Equal(t, "kit-test", loc.Query().Get("client_id"))
			assert.NotEmpty(t, loc.Query().Get("nonce"))
			assert.Equal(t, "S256", loc.Query().Get("code_challenge_method"))
		})
	}
}
