package login

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/oauth2"

	"hop.top/kit/go/transport/api"
	"hop.top/kit/go/transport/authn"
	"hop.top/kit/go/transport/cmdsurface"
)

// DefaultName is the provider slug, and so the route segment, when
// [Config.Name] is empty: GET /oauth/login/authorize.
const DefaultName = "login"

// Config configures one sign-in.
type Config struct {
	// Name is the provider slug in the routes; empty means [DefaultName].
	Name string
	// Prefix is the route prefix; empty means "/oauth", cmdsurface's.
	Prefix string
	// Issuer is the OpenID provider's issuer URL: https, or http to a
	// loopback host. Its discovery document yields the endpoints, on the
	// first sign-in.
	Issuer string
	// ClientID and ClientSecret identify this application to the provider.
	// A public client leaves the secret empty.
	ClientID     string
	ClientSecret string
	// RedirectURL is the absolute URL of the callback route, as
	// registered with the provider.
	RedirectURL string
	// Scopes are requested besides openid, which is always sent.
	Scopes []string
	// ReturnOrigins lists the origins (scheme://host[:port]) a return_to
	// may name besides this host. A path on this host is always accepted.
	ReturnOrigins []string
	// CheckResponseIssuer requires the RFC 9207 iss parameter on the
	// callback and compares it with Issuer. Leave it off for a provider
	// that does not send one.
	CheckResponseIssuer bool
	// SecureCookie marks the state-binding cookie Secure even when the
	// request did not arrive over TLS, behind a TLS-terminating proxy.
	SecureCookie bool
	// HTTPClient fetches discovery and exchanges the code; nil means the
	// default client with a timeout.
	HTTPClient *http.Client
}

func (c Config) name() string {
	if c.Name == "" {
		return DefaultName
	}
	return c.Name
}

func (c Config) validate() error {
	if err := authn.CheckURL(c.Issuer); err != nil {
		return fmt.Errorf("login: issuer: %w", err)
	}
	if c.ClientID == "" {
		return errors.New("login: no client id")
	}
	u, err := url.Parse(c.RedirectURL)
	if err != nil || !u.IsAbs() || u.Fragment != "" {
		return fmt.Errorf("login: redirect URL %q is not an absolute URL", c.RedirectURL)
	}
	for _, o := range c.ReturnOrigins {
		ou, err := url.Parse(o)
		if err != nil || ou.Host == "" || (ou.Scheme != "https" && ou.Scheme != "http") ||
			(ou.Path != "" && ou.Path != "/") || ou.RawQuery != "" || ou.User != nil {
			return fmt.Errorf("login: return origin %q is not scheme://host[:port]", o)
		}
	}
	return nil
}

// provider is the cmdsurface provider the routes are built from.
func (c Config) provider() (cmdsurface.PKCEProvider, error) {
	if err := c.validate(); err != nil {
		return cmdsurface.PKCEProvider{}, err
	}
	scopes := slices.Clone(c.Scopes)
	if !slices.Contains(scopes, oidcScope) {
		scopes = append([]string{oidcScope}, scopes...)
	}
	disc := newDiscoverer(c.Issuer, c.HTTPClient)
	p := cmdsurface.PKCEProvider{
		Name: c.name(),
		Config: oauth2.Config{
			ClientID: c.ClientID, ClientSecret: c.ClientSecret,
			RedirectURL: c.RedirectURL, Scopes: scopes,
		},
		HTTPClient:   c.HTTPClient,
		SecureCookie: c.SecureCookie,
		Login: &cmdsurface.PKCELogin{
			Endpoint: disc.endpoint,
			ReturnTo: func(raw string) (string, error) { return checkReturn(raw, c.ReturnOrigins) },
		},
	}
	if c.CheckResponseIssuer {
		p.ExpectedIssuer = c.Issuer
	}
	return p, nil
}

// oidcScope is the scope that makes the provider issue an ID token.
const oidcScope = "openid"

// Mount registers the sign-in routes on r:
//
//	GET {prefix}/{name}/authorize   start: nonce, PKCE, binding cookie
//	GET {prefix}/{name}/callback    state check, code exchange
//
// states keeps the sign-in context between the two; see
// [cmdsurface.NewInMemoryPKCEStateStore].
func Mount(r *api.Router, c Config, states cmdsurface.PKCEDataStore) error {
	p, err := c.provider()
	if err != nil {
		return err
	}
	var opts []cmdsurface.OAuthOption
	if prefix := strings.TrimSpace(c.Prefix); prefix != "" {
		opts = append(opts, cmdsurface.WithOAuthPrefix(prefix))
	}
	return cmdsurface.MountOAuthPKCE(r, []cmdsurface.PKCEProvider{p}, states, opts...)
}
