// Package logintest is an in-process OpenID Connect provider for testing a
// browser sign-in: discovery, key set, authorization endpoint and token
// endpoint, with an authorization code that is single use and bound to its
// PKCE challenge, as a real provider's is. Its keys are generated per
// instance; nothing here talks to the network.
package logintest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// IdP is a running fake identity provider. Set its exported fields before
// the first request; they are read without a lock.
type IdP struct {
	*httptest.Server

	// ClientID and ClientSecret are what the token endpoint accepts. A
	// request for another client_id is refused; the secret is checked
	// only when ClientSecret is set.
	ClientID     string
	ClientSecret string
	// RedirectURIs are the callback URLs /authorize accepts.
	RedirectURIs []string
	// Subject is the sub of the signed-in user.
	Subject string
	// SendIssuer adds the RFC 9207 iss parameter to authorization
	// responses.
	SendIssuer bool
	// Deny makes /authorize answer access_denied.
	Deny bool
	// DiscoveryIssuer, when set, is the issuer the discovery document
	// names instead of the provider's own: a document that belongs to
	// another provider.
	DiscoveryIssuer string
	// OmitIDToken makes the token endpoint answer without an id_token, as
	// a provider that ignored the openid scope would.
	OmitIDToken bool
	// KeysDown makes the key set endpoint answer 503.
	KeysDown bool

	key *ecdsa.PrivateKey
	kid string

	mu       sync.Mutex
	codes    map[string]codeGrant
	claims   func(map[string]any)
	tokenHit int
	discHits int
	authz    []url.Values
}

type codeGrant struct {
	clientID, redirectURI, challenge, nonce string
	subject                                 string
	used                                    bool
}

// New starts a provider, closed with the test.
func New(t testing.TB) *IdP {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	p := &IdP{
		ClientID: "client-1", Subject: "user-1",
		key: key, kid: "k1", codes: map[string]codeGrant{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", p.discovery)
	mux.HandleFunc("/jwks", p.jwks)
	mux.HandleFunc("/authorize", p.authorize)
	mux.HandleFunc("/token", p.token)
	p.Server = httptest.NewServer(mux)
	t.Cleanup(p.Close)
	return p
}

// Issuer is the provider's issuer identifier.
func (p *IdP) Issuer() string { return p.URL }

// AuthorizeURL, TokenURL and JWKSURL are the provider's endpoints.
func (p *IdP) AuthorizeURL() string { return p.URL + "/authorize" }
func (p *IdP) TokenURL() string     { return p.URL + "/token" }
func (p *IdP) JWKSURL() string      { return p.URL + "/jwks" }

// TokenRequests counts the requests the token endpoint has answered.
func (p *IdP) TokenRequests() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.tokenHit
}

// DiscoveryRequests counts the requests the discovery document has
// answered.
func (p *IdP) DiscoveryRequests() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.discHits
}

// AuthorizeRequests returns the query of every request /authorize has
// answered, oldest first.
func (p *IdP) AuthorizeRequests() []url.Values {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]url.Values(nil), p.authz...)
}

// SetClaims installs fn, which edits the claims of every ID token issued
// from now on (override the nonce, drop a claim, add a tenant). Nil
// restores the defaults.
func (p *IdP) SetClaims(fn func(claims map[string]any)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.claims = fn
}

// Sign signs claims as a compact JWS with the provider's key, for a test
// that needs an ID token the provider did not issue itself.
func (p *IdP) Sign(claims map[string]any) (string, error) {
	sig, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.ES256, Key: jose.JSONWebKey{Key: p.key, KeyID: p.kid}},
		(&jose.SignerOptions{}).WithType("JWT"))
	if err != nil {
		return "", err
	}
	return jwt.Signed(sig).Claims(claims).Serialize()
}

func (p *IdP) discovery(w http.ResponseWriter, _ *http.Request) {
	p.mu.Lock()
	p.discHits++
	p.mu.Unlock()
	iss := p.URL
	if p.DiscoveryIssuer != "" {
		iss = p.DiscoveryIssuer
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                 iss,
		"authorization_endpoint": p.AuthorizeURL(),
		"token_endpoint":         p.TokenURL(),
		"jwks_uri":               p.JWKSURL(),
	})
}

func (p *IdP) jwks(w http.ResponseWriter, _ *http.Request) {
	if p.KeysDown {
		http.Error(w, "down", http.StatusServiceUnavailable)
		return
	}
	pub := jose.JSONWebKey{Key: &p.key.PublicKey, KeyID: p.kid, Algorithm: string(jose.ES256), Use: "sig"}
	writeJSON(w, http.StatusOK, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{pub}})
}

func (p *IdP) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p.mu.Lock()
	p.authz = append(p.authz, q)
	p.mu.Unlock()
	redirect := q.Get("redirect_uri")
	known := false
	for _, u := range p.RedirectURIs {
		known = known || u == redirect
	}
	switch {
	case !known:
		http.Error(w, "unregistered redirect_uri", http.StatusBadRequest)
		return
	case q.Get("client_id") != p.ClientID || q.Get("response_type") != "code":
		http.Error(w, "bad client or response_type", http.StatusBadRequest)
		return
	case q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "":
		http.Error(w, "PKCE S256 required", http.StatusBadRequest)
		return
	}
	out := url.Values{"state": {q.Get("state")}}
	if p.SendIssuer {
		out.Set("iss", p.URL)
	}
	if p.Deny {
		out.Set("error", "access_denied")
	} else {
		code := random()
		p.mu.Lock()
		p.codes[code] = codeGrant{
			clientID: q.Get("client_id"), redirectURI: redirect,
			challenge: q.Get("code_challenge"), nonce: q.Get("nonce"), subject: p.Subject,
		}
		p.mu.Unlock()
		out.Set("code", code)
	}
	http.Redirect(w, r, redirect+"?"+out.Encode(), http.StatusFound)
}

func (p *IdP) token(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	p.tokenHit++
	p.mu.Unlock()
	if err := r.ParseForm(); err != nil {
		oauthError(w, "invalid_request")
		return
	}
	f := r.PostForm
	if f.Get("grant_type") != "authorization_code" || f.Get("client_id") != p.ClientID ||
		(p.ClientSecret != "" && f.Get("client_secret") != p.ClientSecret) {
		oauthError(w, "invalid_client")
		return
	}
	p.mu.Lock()
	g, ok := p.codes[f.Get("code")]
	if ok {
		// Single use: a second exchange fails, whoever makes it.
		used := g.used
		g.used = true
		p.codes[f.Get("code")] = g
		ok = !used
	}
	claims := p.claims
	p.mu.Unlock()
	sum := sha256.Sum256([]byte(f.Get("code_verifier")))
	if !ok || g.redirectURI != f.Get("redirect_uri") ||
		g.challenge != base64.RawURLEncoding.EncodeToString(sum[:]) {
		oauthError(w, "invalid_grant")
		return
	}
	now := time.Now()
	c := map[string]any{
		"iss": p.URL, "sub": g.subject, "aud": g.clientID, "azp": g.clientID,
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(), "jti": random(),
		"nonce": g.nonce, "tenant": "acme", "scope": "read write",
	}
	if claims != nil {
		claims(c)
	}
	idToken, err := p.Sign(c)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	out := map[string]any{"access_token": random(), "token_type": "Bearer", "expires_in": 3600}
	if !p.OmitIDToken {
		out["id_token"] = idToken
	}
	writeJSON(w, http.StatusOK, out)
}

func oauthError(w http.ResponseWriter, code string) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": code})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func random() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
