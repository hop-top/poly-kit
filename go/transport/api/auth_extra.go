package api

import (
	"encoding/json"
	"reflect"
	"strings"
)

// The Meta.Extra entries a verified credential contributes, beside
// "scopes": how the caller was verified and the token claims a
// consumer records or reads a delegation from. Every key carries
// [ExtraAuthPrefix]; a transport drops any such key a client wrote
// (see [IsAuthExtraKey]), so they are only ever the verifier's.
const (
	ExtraAuthPrefix          = "auth."
	ExtraAuthMethod          = ExtraAuthPrefix + "method"
	ExtraAuthIssuer          = ExtraAuthPrefix + "iss"
	ExtraAuthTokenID         = ExtraAuthPrefix + "jti"
	ExtraAuthKeyID           = ExtraAuthPrefix + "kid"
	ExtraAuthAuthorizedParty = ExtraAuthPrefix + "azp"
	ExtraAuthActor           = ExtraAuthPrefix + "act"
)

// IsAuthExtraKey reports whether key is reserved to the verifier.
func IsAuthExtraKey(key string) bool {
	return strings.HasPrefix(key, ExtraAuthPrefix)
}

// AuthExtraOf returns the Meta.Extra entries claims contribute: one
// per non-empty field of a [Claims], or, from a string-keyed map (a
// decoded JWT payload), iss, jti, azp and act. act is compact JSON.
// Nil when there are none.
func AuthExtraOf(claims any) map[string]string {
	var c Claims
	switch v := claims.(type) {
	case Claims:
		c = v
	case *Claims:
		if v == nil {
			return nil
		}
		c = *v
	default:
		rv := reflect.ValueOf(claims)
		if !rv.IsValid() || rv.Kind() != reflect.Map || rv.Type().Key().Kind() != reflect.String {
			return nil
		}
		c = Claims{
			Issuer:          mapString(rv, "iss"),
			ID:              mapString(rv, "jti"),
			AuthorizedParty: mapString(rv, "azp"),
			Actor:           mapJSON(rv, "act"),
		}
	}
	var out map[string]string
	for k, v := range map[string]string{
		ExtraAuthMethod:          c.Method,
		ExtraAuthIssuer:          c.Issuer,
		ExtraAuthTokenID:         c.ID,
		ExtraAuthKeyID:           c.KeyID,
		ExtraAuthAuthorizedParty: c.AuthorizedParty,
		ExtraAuthActor:           c.Actor,
	} {
		if v == "" {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		out[k] = v
	}
	return out
}

// mapJSON reads key from a string-keyed map value as compact JSON;
// empty when absent or null.
func mapJSON(rv reflect.Value, key string) string {
	v := rv.MapIndex(reflect.ValueOf(key))
	if !v.IsValid() || (v.Kind() == reflect.Interface && v.IsNil()) {
		return ""
	}
	raw, err := json.Marshal(v.Interface())
	if err != nil {
		return ""
	}
	return string(raw)
}
