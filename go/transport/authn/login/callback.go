package login

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"slices"

	"hop.top/kit/go/transport/api"
	"hop.top/kit/go/transport/authn"
	"hop.top/kit/go/transport/cmdsurface"
)

// Identity is a person the provider vouched for: what the callback hands
// [Config.OnLogin].
type Identity struct {
	// Claims is the api.Claims every verifier yields: Subject from sub,
	// Tenant from the tenant claim, Scopes from the ID token, Method
	// [authn.MethodSession], Issuer from iss, AuthorizedParty from azp
	// and ID from jti when the token carries them.
	Claims api.Claims
	// ReturnURL is the checked return_to the sign-in started with, ""
	// when it had none.
	ReturnURL string
}

// The refusals a callback shows. Each is fixed text: a token, a claim or
// a provider's error never reaches the browser.
var (
	refuseToken = &cmdsurface.LoginRefusal{
		Status: http.StatusUnauthorized, Code: "invalid_id_token", Message: "ID token not accepted",
	}
	refuseNonce = &cmdsurface.LoginRefusal{
		Status: http.StatusUnauthorized, Code: "invalid_nonce", Message: "ID token does not belong to this sign-in",
	}
	refuseTenant = &cmdsurface.LoginRefusal{
		Status: http.StatusForbidden, Code: "tenant_not_allowed", Message: "tenant is not permitted to sign in",
	}
	refuseKeys = &cmdsurface.LoginRefusal{
		Status: http.StatusServiceUnavailable, Code: "unavailable", Message: "identity provider keys unavailable",
	}
)

// callback is the leaf MountOAuthPKCE's callback route hands the code
// exchange to: it verifies the ID token and maps it to an identity.
type callback struct {
	cfg      Config
	verifier *authn.Verifier
}

func (c Config) callback() (*callback, error) {
	if c.Verifier != nil {
		return &callback{cfg: c, verifier: c.Verifier}, nil
	}
	opts := c.Verify
	opts.Audience = []string{c.ClientID}
	remote := c.Remote
	if remote.HTTPClient == nil {
		remote.HTTPClient = c.HTTPClient
	}
	v, err := authn.NewOIDC(c.Issuer, remote, opts)
	if err != nil {
		return nil, err
	}
	return &callback{cfg: c, verifier: v}, nil
}

func (cb *callback) complete(w http.ResponseWriter, r *http.Request, res cmdsurface.PKCELoginResult) error {
	id, err := cb.identify(r, res)
	if err != nil {
		return err
	}
	onLogin := cb.cfg.OnLogin
	if onLogin == nil {
		onLogin = cb.cfg.Sessions.SignIn
	}
	return onLogin(w, r, id)
}

// identify verifies the ID token and maps it. The order matters: the
// signature and standard claims first, then that this browser asked for
// this token (nonce), then who is allowed in (tenant).
func (cb *callback) identify(r *http.Request, res cmdsurface.PKCELoginResult) (Identity, error) {
	tok, err := cb.verifier.Verify(r.Context(), res.IDToken)
	switch {
	case errors.Is(err, authn.ErrKeySetUnavailable):
		return Identity{}, refuseKeys
	case err != nil:
		return Identity{}, refuseToken
	}
	// OpenID Connect Core 3.1.3.7: with several audiences the token must
	// say it was issued to this client.
	if len(tok.Audience) > 1 && tok.AuthorizedParty != cb.cfg.ClientID {
		return Identity{}, refuseToken
	}
	if !nonceMatches(tok, res.Nonce) {
		return Identity{}, refuseNonce
	}
	if len(cb.cfg.Tenants) > 0 && !slices.Contains(cb.cfg.Tenants, tok.Tenant) {
		return Identity{}, refuseTenant
	}
	claims := tok.Claims()
	claims.Method = authn.MethodSession
	claims.KeyID, claims.Actor = "", ""
	return Identity{Claims: claims, ReturnURL: res.ReturnURL}, nil
}

// nonceMatches compares the ID token's nonce with the one issued to this
// browser. The verifier checks the signature and the standard claims; the
// nonce is the one claim it cannot know.
func nonceMatches(tok *authn.Token, want string) bool {
	got, _ := tok.Raw["nonce"].(string)
	if got == "" || want == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}
