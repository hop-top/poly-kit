package authn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"hop.top/kit/go/transport/api"
)

// DefaultClockSkew is the tolerance [Options.ClockSkew] defaults to:
// how far the verifier's clock may disagree with the issuer's when it
// checks exp, nbf and iat.
const DefaultClockSkew = time.Minute

// DefaultSubjectClaim is the claim the principal is read from unless
// [Options.SubjectClaim] names another.
const DefaultSubjectClaim = "sub"

// DefaultTenantClaim is the claim the tenant is read from unless
// [Options.TenantClaim] names another.
const DefaultTenantClaim = "tenant"

// The methods a credential reports in [api.Claims].Method: the serve
// auth mode that accepted it.
const (
	MethodJWT    = "jwt"
	MethodJWKS   = "jwks"
	MethodOIDC   = "oidc"
	MethodAPIKey = "apikey"
	// MethodSession is a browser session: the person signed in through
	// an identity provider (see the login package) and holds a cookie.
	MethodSession = "session"
)

// Errors a verification wraps, for errors.Is.
var (
	// ErrNoToken is a request that carries no bearer token.
	ErrNoToken = errors.New("authn: no bearer token")
	// ErrInvalidToken is a token that failed verification: malformed,
	// signed by no trusted key, expired, not yet valid, for another
	// issuer or audience, or refused by [Options.Check].
	ErrInvalidToken = errors.New("authn: invalid token")
	// ErrKeySetUnavailable is a remote key set (JWKS or OIDC) that
	// could not be fetched, or an API key store that could not be
	// read: the token was not judged, and a later attempt may succeed.
	ErrKeySetUnavailable = errors.New("authn: key set unavailable")
)

// algorithms are the signature algorithms a token may use: asymmetric
// only. "none" is never accepted, and neither is HMAC, whose shared
// secret would let every verifier mint tokens.
var algorithms = []jose.SignatureAlgorithm{
	jose.EdDSA,
	jose.RS256, jose.RS384, jose.RS512,
	jose.PS256, jose.PS384, jose.PS512,
	jose.ES256, jose.ES384, jose.ES512,
}

// Options are the checks every verifier applies beyond the signature.
type Options struct {
	// Issuer, when set, must equal the token's iss.
	Issuer string
	// Audience, when set, must intersect the token's aud.
	Audience []string
	// ClockSkew tolerates clock disagreement on exp, nbf and iat.
	// Zero means [DefaultClockSkew]; a negative value tolerates none.
	ClockSkew time.Duration
	// SubjectClaim names the claim holding the principal; empty means
	// [DefaultSubjectClaim]. An issuer that mints a per-application sub
	// names a stable one here (Entra ID's oid, for one). The claim must
	// hold a non-empty string; sub is then not required.
	SubjectClaim string
	// TenantClaim names the claim holding the tenant; empty means
	// [DefaultTenantClaim].
	TenantClaim string
	// Check, when set, runs after every other check passed; a non-nil
	// error refuses the token. It is the revocation hook: look the
	// token's jti, subject or issue time up in a deny list.
	Check func(ctx context.Context, t *Token) error
	// Now is the clock; nil means time.Now. For tests.
	Now func() time.Time
}

func (o Options) now() time.Time {
	if o.Now != nil {
		return o.Now()
	}
	return time.Now()
}

func (o Options) skew() time.Duration {
	switch {
	case o.ClockSkew == 0:
		return DefaultClockSkew
	case o.ClockSkew < 0:
		return 0
	}
	return o.ClockSkew
}

// Token is a verified token.
type Token struct {
	// Subject is the principal: sub, or the claim
	// [Options.SubjectClaim] names.
	Subject string `json:"sub"`
	// Tenant is the tenant claim's value, empty when absent.
	Tenant string `json:"tenant,omitempty"`
	// Scopes are the entitlements the token carries.
	Scopes []string `json:"scopes,omitempty"`
	// Issuer is iss.
	Issuer string `json:"iss,omitempty"`
	// Audience is aud.
	Audience []string `json:"aud,omitempty"`
	// ID is jti.
	ID string `json:"jti,omitempty"`
	// KeyID is the kid of the key that verified the signature.
	KeyID string `json:"kid,omitempty"`
	// AuthorizedParty is azp: the client the token was issued to.
	AuthorizedParty string `json:"azp,omitempty"`
	// Actor is act (RFC 8693 §4.1) as compact JSON, empty unless the
	// claim is an object.
	Actor string `json:"act,omitempty"`
	// Method is how the token was verified: [MethodJWT],
	// [MethodJWKS] or [MethodOIDC].
	Method string `json:"-"`
	// IssuedAt, NotBefore and Expiry are iat, nbf and exp; zero when
	// absent (exp never is).
	IssuedAt  time.Time `json:"iat,omitzero"`
	NotBefore time.Time `json:"nbf,omitzero"`
	Expiry    time.Time `json:"exp"`
	// Raw holds every claim the payload carries.
	Raw map[string]any `json:"-"`
}

// Claims returns the claims value an [api.AuthFunc] hands the
// transports: principal, tenant, scopes, and how the token was
// verified (see [api.AuthExtraOf]).
func (t *Token) Claims() api.Claims {
	return api.Claims{
		Subject: t.Subject, Tenant: t.Tenant, Scopes: t.Scopes,
		Method: t.Method, Issuer: t.Issuer, ID: t.ID, KeyID: t.KeyID,
		AuthorizedParty: t.AuthorizedParty, Actor: t.Actor,
	}
}

// keySource yields the candidate keys for a token's kid; an empty kid
// yields every signing key. It returns [ErrKeySetUnavailable] when it
// has no key set to look in.
type keySource interface {
	lookup(ctx context.Context, kid string) ([]jose.JSONWebKey, error)
}

// Verifier verifies bearer tokens against one key source.
type Verifier struct {
	keys   keySource
	opts   Options
	method string
}

// Verify checks raw, a compact JWS, and returns the token it carries.
// Every refusal wraps [ErrInvalidToken], except a remote key set that
// could not be fetched, which wraps [ErrKeySetUnavailable].
func (v *Verifier) Verify(ctx context.Context, raw string) (*Token, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ErrNoToken
	}
	tok, err := jwt.ParseSigned(raw, algorithms)
	if err != nil {
		return nil, invalid("%v", err)
	}
	if len(tok.Headers) != 1 {
		return nil, invalid("want one signature, got %d", len(tok.Headers))
	}
	hdr := tok.Headers[0]
	keys, err := v.keys.lookup(ctx, hdr.KeyID)
	if err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		if hdr.KeyID != "" {
			return nil, invalid("no trusted key has kid %q", hdr.KeyID)
		}
		return nil, invalid("no trusted key")
	}

	var (
		std     jwt.Claims
		payload map[string]any
		used    *jose.JSONWebKey
	)
	for i := range keys {
		k := &keys[i]
		if k.Algorithm != "" && k.Algorithm != hdr.Algorithm {
			continue
		}
		if err := tok.Claims(k.Key, &std, &payload); err == nil {
			used = k
			break
		}
	}
	if used == nil {
		return nil, invalid("signature verifies with no trusted key")
	}

	if std.Expiry == nil {
		return nil, invalid("no exp: a token must expire")
	}
	exp := jwt.Expected{Issuer: v.opts.Issuer, Time: v.opts.now()}
	if err := std.ValidateWithLeeway(exp, v.opts.skew()); err != nil {
		if errors.Is(err, jwt.ErrInvalidIssuer) {
			return nil, invalid("issuer %q is not %q", std.Issuer, v.opts.Issuer)
		}
		return nil, invalid("%v", strings.TrimPrefix(err.Error(), "go-jose/go-jose/jwt: validation failed, "))
	}
	if len(v.opts.Audience) > 0 && !audienceMatches(std.Audience, v.opts.Audience) {
		return nil, invalid("audience %v does not include %s", []string(std.Audience),
			strings.Join(v.opts.Audience, " or "))
	}
	subject, err := v.opts.subject(std, payload)
	if err != nil {
		return nil, err
	}

	t := &Token{
		Subject:  subject,
		Issuer:   std.Issuer,
		Audience: []string(std.Audience),
		ID:       std.ID,
		KeyID:    used.KeyID,
		Expiry:   std.Expiry.Time(),
		Tenant:   stringClaim(payload, v.opts.tenantClaim()),
		Scopes:   api.ScopesOf(payload),
		Raw:      payload,
		Method:   v.method,

		AuthorizedParty: stringClaim(payload, "azp"),
		Actor:           objectClaim(payload, "act"),
	}
	if t.KeyID == "" {
		t.KeyID = hdr.KeyID
	}
	if std.IssuedAt != nil {
		t.IssuedAt = std.IssuedAt.Time()
	}
	if std.NotBefore != nil {
		t.NotBefore = std.NotBefore.Time()
	}
	if v.opts.Check != nil {
		if err := v.opts.Check(ctx, t); err != nil {
			return nil, invalid("%v", err)
		}
	}
	return t, nil
}

// AuthFunc returns the verifier as an [api.AuthFunc]: it reads the
// bearer token from the Authorization header and returns the token's
// [api.Claims].
func (v *Verifier) AuthFunc() api.AuthFunc {
	return func(r *http.Request) (any, error) {
		raw, err := BearerToken(r)
		if err != nil {
			return nil, err
		}
		t, err := v.Verify(r.Context(), raw)
		if err != nil {
			return nil, err
		}
		return t.Claims(), nil
	}
}

// BearerToken returns the token of r's "Authorization: Bearer"
// header (RFC 6750 §2.1; the scheme is case-insensitive). A request
// without one wraps [ErrNoToken].
func BearerToken(r *http.Request) (string, error) {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if h == "" {
		return "", ErrNoToken
	}
	scheme, tok, ok := strings.Cut(h, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(tok) == "" {
		return "", fmt.Errorf("%w: the Authorization header is not a bearer token", ErrNoToken)
	}
	return strings.TrimSpace(tok), nil
}

// audienceMatches reports whether a token's aud names one of want.
// Values compare exactly, except that a trailing slash is ignored: an
// RFC 8707 resource indicator and the aud an issuer mints from it
// disagree on it routinely (the MCP SDK's oauthex.MatchesResource
// relaxes the same way), while scheme, host, port and the rest of the
// path stay strict.
func audienceMatches(aud jwt.Audience, want []string) bool {
	for _, w := range want {
		for _, a := range aud {
			if a == w || strings.TrimSuffix(a, "/") == strings.TrimSuffix(w, "/") {
				return true
			}
		}
	}
	return false
}

// subject reads the principal from sub, or from the claim
// [Options.SubjectClaim] names. Unlike the tenant, a number is
// refused: ports format numbers differently, and one caller must not
// become two principals.
func (o Options) subject(std jwt.Claims, payload map[string]any) (string, error) {
	name, sub := DefaultSubjectClaim, std.Subject
	if o.SubjectClaim != "" && o.SubjectClaim != DefaultSubjectClaim {
		name = o.SubjectClaim
		v := payload[name]
		s, ok := v.(string)
		if v != nil && !ok {
			return "", invalid("%s is not a string", name)
		}
		sub = s
	}
	if sub == "" {
		return "", invalid("no %s: the token names no principal", name)
	}
	return sub, nil
}

func (o Options) tenantClaim() string {
	if o.TenantClaim != "" {
		return o.TenantClaim
	}
	return DefaultTenantClaim
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidToken, fmt.Sprintf(format, args...))
}

// objectClaim reads an object claim as compact JSON; anything else
// reads empty.
func objectClaim(payload map[string]any, name string) string {
	obj, ok := payload[name].(map[string]any)
	if !ok {
		return ""
	}
	raw, err := json.Marshal(obj)
	if err != nil {
		return ""
	}
	return string(raw)
}

// stringClaim reads a string claim; a number is formatted, anything
// else reads empty.
func stringClaim(payload map[string]any, name string) string {
	switch v := payload[name].(type) {
	case string:
		return v
	case float64, json.Number:
		return fmt.Sprint(v)
	}
	return ""
}
