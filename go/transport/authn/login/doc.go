// Package login signs a person in through an OpenID Connect provider and
// holds the result as a server-side session. It is the browser half of
// kit's authn: [authn] verifies the bearer token a client already holds,
// this package gets a person a credential in the first place.
//
// The flow is the authorization code flow with PKCE (S256). The authorize
// and callback routes are cmdsurface.MountOAuthPKCE's: its state store, its
// browser-binding cookie, its code exchange. This package adds what a
// sign-in needs on top: a nonce that binds the ID token to the browser that
// asked for it, a return URL checked against an allow-list, ID token
// verification, and the session.
package login
