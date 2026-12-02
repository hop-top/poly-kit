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
	// ErrorRedirect, when set, is where a refused sign-in sends the
	// browser, with ?error=<code>; empty renders a plain text page.
	ErrorRedirect string
	// HTTPClient fetches discovery and exchanges the code; nil means the
	// default client with a timeout.
	HTTPClient *http.Client

	// Verify are the checks the ID token gets beyond its signature:
	// SubjectClaim, TenantClaim, ClockSkew and Check. Issuer is the
	// configured one and Audience the client id, whatever is set here.
	Verify authn.Options
	// Verifier, when set, verifies the ID token instead of one built from
	// Issuer, Verify and Remote: a service that also verifies bearer tokens
	// of the same issuer shares its key cache. It must require the client
	// id as audience; Verify and Remote are then unused.
	Verifier *authn.Verifier
	// Remote configures the provider's key set cache. Its HTTPClient
	// defaults to Config.HTTPClient.
	Remote authn.Remote
	// Tenants, when set, lists the tenants that may sign in: an ID token
	// whose tenant claim is not one of them, or has none, is refused. The
	// claim is read only from tokens the configured issuer signed. Empty
	// accepts any tenant, for a single-tenant provider.
	Tenants []string
	// Sessions, when set, holds the signed-in person as a session: the
	// default OnLogin is [Sessions.SignIn], and Mount adds the session
	// routes.
	Sessions *Sessions
	// OnLogin receives the verified identity and writes the response:
	// it owns the cookie and the redirect (to Identity.ReturnURL, which
	// the return allow-list already passed). An error is shown as a
	// sign-in failure and nothing more. Nil means Sessions.SignIn; one
	// of the two is required.
	OnLogin func(w http.ResponseWriter, r *http.Request, id Identity) error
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
	if c.OnLogin == nil && c.Sessions == nil {
		return errors.New("login: no Sessions or OnLogin: nothing receives the signed-in identity")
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
	cb, err := c.callback()
	if err != nil {
		return cmdsurface.PKCEProvider{}, err
	}
	p := cmdsurface.PKCEProvider{
		Name: c.name(),
		Config: oauth2.Config{
			ClientID: c.ClientID, ClientSecret: c.ClientSecret,
			RedirectURL: c.RedirectURL, Scopes: scopes,
		},
		HTTPClient:    c.HTTPClient,
		SecureCookie:  c.SecureCookie,
		ErrorRedirect: c.ErrorRedirect,
		Login: &cmdsurface.PKCELogin{
			Endpoint: disc.endpoint,
			ReturnTo: func(raw string) (string, error) { return checkReturn(raw, c.ReturnOrigins) },
			Complete: cb.complete,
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
//	GET {prefix}/{name}/callback    state check, code exchange, ID token
//
// and, with [Config.Sessions]:
//
//	GET  {prefix}/{name}/session    who the cookie is, and its CSRF token
//	POST {prefix}/{name}/logout     ends the session (CSRF token required)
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
	if err := cmdsurface.MountOAuthPKCE(r, []cmdsurface.PKCEProvider{p}, states, opts...); err != nil {
		return err
	}
	if c.Sessions != nil {
		c.Sessions.mountSessionRoutes(r, c.routeBase())
	}
	return nil
}

// Route is one route [Mount] registers.
type Route struct{ Method, Path string }

// Routes lists the routes [Mount] registers for c, so a service can let
// them past its authentication guard: each answers before there is a
// session, or authenticates by the cookie itself.
func (c Config) Routes() []Route {
	base := c.routeBase()
	rs := []Route{{http.MethodGet, base + "/authorize"}, {http.MethodGet, base + "/callback"}}
	if c.Sessions != nil {
		rs = append(rs, Route{http.MethodGet, base + "/session"}, Route{http.MethodPost, base + "/logout"})
	}
	return rs
}
