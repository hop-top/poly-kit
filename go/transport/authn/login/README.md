# login

## What it answers

How a person in a browser signs in through an OpenID Connect provider and
is then authenticated on every kit surface. A client that already holds a
bearer token wants [`authn`](../README.md) alone.

## Use it when

- configure it, no code → `services.<svc>.auth.mode: session` and the `auth.session` block ([keys](../../../../docs/contracts/serve-lifecycle.md#browser-sessions))
- mount the routes in your own host → `Mount(router, Config, states)`; `Config.Routes()` lists them for your guard
- hold the signed-in person → `NewSessions(SessionConfig{Store})`; `Sessions.SignIn` is the default `OnLogin`
- one authenticator for cookie then bearer → `Sessions.Chain(bearer)`, an `api.AuthFunc` for the api, mcp and rpc surfaces
- keep sessions across restarts and processes → `NewKVSessionStore(kv)` over sqlite or badger, with `NewKVStateStore(kv)` for the sign-in state
- many hosts → any scs store as `SessionConfig.Store`
- test against a provider → `logintest.New(t)`; discovery of a real one → `logintest.CassetteClient`

## Quick start

`example_test.go` is a whole host: sessions, the sign-in routes, and the
guard that accepts the cookie, then a bearer token. The page reads
`GET {prefix}/login/session` for its `csrf_token` and sends it as
`X-CSRF-Token` on writes; `POST {prefix}/login/logout` ends the session.

## Contract

- Authorization code with PKCE (S256); the state is bound to the browser by a cookie, single use, and carries the nonce and the return URL.
- The ID token is verified as `authn.NewOIDC` verifies a bearer token (audience: the client id), then its `nonce` must equal the one issued to that browser. A refusal shows fixed text, never a token, code or claim.
- A session is `api.Claims` with `Method: session`, `Issuer`, `AuthorizedParty`, `ID` from the ID token. The record holds no provider token; the cookie is an opaque id, stored hashed.
- Lifetimes: 30m idle, 12h absolute (`IdleTTL`, `AbsoluteTTL`; config `idle_ttl`, `absolute_ttl`). The absolute lifetime counts from sign-in: `Rotate` renews the id, not the deadline.
- A cookie-authenticated write needs `X-CSRF-Token`, an rpc call included; a bearer request needs none, and wins over a stale cookie.
- Threats covered: login CSRF (state bound to the browser), session fixation (sign-in never adopts the browser's id), open redirect (`return_to` is a path here or an allowed origin), cookie tossing (`__Host-` prefix), token replay (nonce, single-use state and code), tenant confusion (tenant read only from the one issuer, optional allow-list).
- Not covered: rate limiting of `/authorize`, which is unauthenticated and writes state; use the serve `rate_limit` block.

## Neighbours

- [`../`](../README.md): bearer verification, `NewOIDC`, `Token`.
- [`../../cmdsurface`](../../cmdsurface/README.md): `MountOAuthPKCE`, `PKCEDataStore`, the state cookie.
- `go/console/cli/service`: `auth.mode: session` wiring, `WithSessions`.
- [`github.com/alexedwards/scs`](https://github.com/alexedwards/scs): cookie, lifetimes, renewal and destroy.

## See also

- [secure-remote-serving.md](../../../../docs/adopters/guides/secure-remote-serving.md#browser-sign-in)
- [serve lifecycle contract](../../../../docs/contracts/serve-lifecycle.md#browser-sessions)
