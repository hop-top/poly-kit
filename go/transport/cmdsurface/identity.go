package cmdsurface

import (
	"maps"
	"net/http"
	"strings"

	"hop.top/kit/go/transport/api"
)

// scopesExtraKey is the Meta.Extra entry the permission gate reads a
// credential's scopes from.
const scopesExtraKey = "scopes"

// establishHTTP returns meta with its identity taken from the verdict
// of the [api.Auth] middleware that ran in front of r, if any did.
//
// A verified request replaces whatever the client claimed (see
// [establishVerified]). An unverified request keeps its claims as
// provenance, except what only a verifier may set (see
// [withoutClaimedAuth]), and leaves Established empty.
func establishHTTP(meta Meta, r *http.Request) Meta {
	meta.Established = EstablishedNone
	meta.Extra = withoutClaimedAuth(meta.Extra)
	if r == nil || !api.Authenticated(r.Context()) {
		return meta
	}
	return establishVerified(meta, api.ClaimsFromContext(r.Context()))
}

// establishVerified returns meta as the verified claims establish it:
// Caller and Tenant the principal and tenant, Extra["scopes"] the
// credential's scopes, the auth.* entries how it was verified (see
// [api.AuthExtraOf]), and Established [EstablishedVerified].
func establishVerified(meta Meta, claims any) Meta {
	meta.Caller, meta.Tenant = api.IdentityOf(claims)
	scopes, auth := api.ScopesOf(claims), api.AuthExtraOf(claims)
	if len(scopes) > 0 || len(auth) > 0 {
		meta.Extra = copyExtraWithout(meta.Extra, "")
		if len(scopes) > 0 {
			meta.Extra[scopesExtraKey] = strings.Join(scopes, ",")
		}
		maps.Copy(meta.Extra, auth)
	}
	meta.Established = EstablishedVerified
	return meta
}

// withoutClaimedAuth returns extra without what only a verifier may
// set: "scopes", which the permission gate would read as a
// credential's, and every auth.* entry ([api.IsAuthExtraKey]). extra
// itself is returned when it holds neither; the caller's map is never
// written.
func withoutClaimedAuth(extra map[string]string) map[string]string {
	claimed := false
	for k := range extra {
		if k == scopesExtraKey || api.IsAuthExtraKey(k) {
			claimed = true
			break
		}
	}
	if !claimed {
		return extra
	}
	out := make(map[string]string, len(extra))
	for k, v := range extra {
		if k != scopesExtraKey && !api.IsAuthExtraKey(k) {
			out[k] = v
		}
	}
	return out
}

// copyExtraWithout returns a copy of extra without key, never nil, so
// a transport never writes into a map the caller still holds.
func copyExtraWithout(extra map[string]string, key string) map[string]string {
	out := make(map[string]string, len(extra)+1)
	for k, v := range extra {
		if k != key {
			out[k] = v
		}
	}
	return out
}

// writeUnauthenticated answers an [ErrAuthRefused] from the bridge on
// an HTTP surface: 401 unauthenticated with a WWW-Authenticate
// challenge, as the edge answers a failed credential.
func writeUnauthenticated(w http.ResponseWriter, err error) {
	api.WriteUnauthenticated(w, "", err.Error())
}
