package login

import (
	"errors"
	"net/http"

	"hop.top/kit/go/transport/api"
	"hop.top/kit/go/transport/authn"
)

// Chain is the one authenticator a served surface installs: the session
// cookie first, then bearer (an OIDC or JWKS token, an API key). The api
// router, the mcp HTTP gate and the rpc interceptor each take an
// [api.AuthFunc], and the identity that comes out is the same
// [api.Claims] whichever credential produced it.
//
//   - A request whose cookie names a live session is authenticated as it,
//     provided a write carries the session's CSRF token ([Sessions.AuthFunc]).
//   - Otherwise, a request with a bearer credential is authenticated by
//     bearer, and needs no CSRF token: a cross-site page cannot make the
//     browser add an Authorization header, which is all the token proves.
//     A stale or CSRF-less cookie does not stop a valid bearer credential.
//   - Otherwise it is refused, naming why the cookie failed when there was
//     one, else what bearer said.
//
// bearer may be nil, for a surface that takes sessions alone.
func (s *Sessions) Chain(bearer api.AuthFunc) api.AuthFunc {
	session := s.AuthFunc()
	return func(r *http.Request) (any, error) {
		claims, serr := session(r)
		if serr == nil {
			return claims, nil
		}
		if bearer == nil {
			return nil, serr
		}
		claims, berr := bearer(r)
		if berr == nil {
			return claims, nil
		}
		// A request that sent no bearer credential is told about its cookie,
		// not about the credential it never had.
		if errors.Is(berr, authn.ErrNoToken) && !errors.Is(serr, ErrNoSession) {
			return nil, serr
		}
		return nil, berr
	}
}
