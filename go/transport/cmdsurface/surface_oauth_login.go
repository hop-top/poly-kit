package cmdsurface

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"

	"golang.org/x/oauth2"

	"hop.top/kit/go/storage/secret/oauth"
)

// PKCELogin turns a [PKCEProvider] into an OpenID Connect sign-in: the
// authorization request carries a nonce, the callback keeps the ID token
// and hands it on instead of minting a refresh-token grant. Set on a
// provider, it needs a [PKCEDataStore]; SecretRef is not used.
type PKCELogin struct {
	// Endpoint resolves the provider's authorization and token endpoints
	// for each request (OpenID discovery, cached by the caller). Nil
	// means Config.Endpoint. A failure answers 502 discovery_failed.
	Endpoint func(ctx context.Context) (oauth2.Endpoint, error)
	// ReturnTo checks the return_to query parameter of /authorize and
	// returns the URL the browser is sent to after sign-in. It is not
	// called when the parameter is absent. An error answers 400
	// invalid_return_to and issues no state. Nil ignores the parameter.
	ReturnTo func(raw string) (string, error)
	// Complete receives the result of a callback whose state, issuer and
	// code exchange passed. On a nil return it has written the response
	// itself: it owns the cookie and the redirect. On an error it has
	// written nothing: a [*LoginRefusal] is rendered as the refusal it
	// names (with ErrorRedirect, as every callback error is), any other
	// error as 500 internal_error. Nil Complete renders the plain
	// success page (or SuccessRedirect).
	Complete func(w http.ResponseWriter, r *http.Request, res PKCELoginResult) error
}

// LoginRefusal is the error a [PKCELogin.Complete] returns to refuse a
// sign-in. The callback shows Code and Message and nothing else, so what
// the provider sent (a token, a claim) never reaches the browser.
type LoginRefusal struct {
	// Status is the HTTP status; outside 4xx and 5xx it is read as 400.
	Status int
	// Code is the machine-readable refusal ("invalid_nonce").
	Code string
	// Message is the fixed text shown with it.
	Message string
}

func (e *LoginRefusal) Error() string { return "cmdsurface: login refused: " + e.Code }

// PKCELoginResult is a completed authorization-code exchange of a
// [PKCELogin] provider. The ID token is unverified: the callback leaf
// checks its signature, claims and Nonce. Formatting is redacted.
type PKCELoginResult struct {
	Provider string
	// IDToken is the raw compact JWS the token endpoint returned.
	IDToken string
	// Nonce is the one issued at /authorize for this browser.
	Nonce string
	// ReturnURL is what ReturnTo accepted at /authorize, "" when none.
	ReturnURL string
}

func (PKCELoginResult) String() string               { return "cmdsurface.PKCELoginResult{[redacted]}" }
func (r PKCELoginResult) GoString() string           { return r.String() }
func (PKCELoginResult) MarshalJSON() ([]byte, error) { return []byte(`"[redacted]"`), nil }
func (r PKCELoginResult) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(r.String())) }

// errNoIDToken marks a token response without an id_token: the provider
// ignored the openid scope, so retrying cannot help.
var errNoIDToken = errors.New("cmdsurface: token endpoint returned no id_token (request the openid scope)")

// validateLogin checks a provider's PKCELogin at mount time.
func (p PKCEProvider) validateLogin(store PKCEStateStore) error {
	if p.Login == nil {
		return nil
	}
	if _, ok := store.(PKCEDataStore); !ok {
		return fmt.Errorf("cmdsurface: pkce provider %s: Login needs a PKCEDataStore", p.Name)
	}
	if p.Config.ClientID == "" || (p.Login.Endpoint == nil && (p.Config.Endpoint.AuthURL == "" || p.Config.Endpoint.TokenURL == "")) {
		return fmt.Errorf("cmdsurface: pkce provider %s: Login needs ClientID and Endpoint (or Login.Endpoint)", p.Name)
	}
	return nil
}

// resolved is the provider's configuration with its endpoints resolved.
func (p PKCEProvider) resolved(ctx context.Context) (oauth2.Config, error) {
	cfg := p.Config
	if p.Login != nil && p.Login.Endpoint != nil {
		ep, err := p.Login.Endpoint(ctx)
		if err != nil {
			return cfg, err
		}
		cfg.Endpoint = ep
	}
	cfg.Endpoint.AuthStyle = oauth2.AuthStyleInParams
	return cfg, nil
}

// loginAuthorizeParams is the per-browser half of a sign-in's
// /authorize: the nonce and the checked return URL. ok is false when it
// answered the request itself.
func loginAuthorizeParams(w http.ResponseWriter, r *http.Request, p PKCEProvider) (data PKCEStateData, ok bool) {
	var nb [32]byte
	if _, err := rand.Read(nb[:]); err != nil {
		oauthWriteError(w, p.errProvider(), http.StatusInternalServerError, "internal_error", "state store failure")
		return data, false
	}
	data.Nonce = base64.RawURLEncoding.EncodeToString(nb[:])
	if raw := r.URL.Query().Get("return_to"); raw != "" && p.Login.ReturnTo != nil {
		to, err := p.Login.ReturnTo(raw)
		if err != nil {
			oauthWriteError(w, p.errProvider(), http.StatusBadRequest, "invalid_return_to", "return_to is not allowed")
			return data, false
		}
		data.ReturnURL = to
	}
	return data, true
}

// loginExchange swaps code for the ID token. Errors wrap the oauth
// package sentinels and never carry token endpoint text.
func loginExchange(ctx context.Context, p PKCEProvider, cfg oauth2.Config, code, verifier string) (string, error) {
	tok, err := pkceExchangeToken(ctx, p, cfg, code, verifier)
	if err != nil {
		return "", err
	}
	raw, _ := tok.Extra("id_token").(string)
	if raw == "" {
		return "", errNoIDToken
	}
	return raw, nil
}

// pkceConsume consumes state, with its sign-in data when p is a login.
func pkceConsume(ctx context.Context, p PKCEProvider, store PKCEStateStore, state, binding string) (string, PKCEStateData, error) {
	if p.Login != nil {
		return store.(PKCEDataStore).ConsumeData(ctx, p.Name, state, binding)
	}
	v, err := store.Consume(ctx, p.Name, state, binding)
	return v, PKCEStateData{}, err
}

// pkceLoginCallback finishes a sign-in callback whose state, issuer and
// provider error checks passed: exchange the code, hand the ID token to
// Login.Complete.
func pkceLoginCallback(
	w http.ResponseWriter, r *http.Request, p PKCEProvider, ep OAuthProvider,
	code, verifier string, data PKCEStateData,
	fail func(http.ResponseWriter, int, string, string, error, bool),
) {
	cfg, err := p.resolved(r.Context())
	if err != nil {
		fail(w, http.StatusBadGateway, "discovery_failed", "provider endpoints unavailable", err, true)
		return
	}
	idToken, err := loginExchange(r.Context(), p, cfg, code, verifier)
	if err != nil {
		status := http.StatusBadGateway
		if !errors.Is(err, oauth.ErrTransient) && !errors.Is(err, errNoIDToken) {
			status = http.StatusBadRequest
		}
		fail(w, status, "exchange_failed", "token exchange failed", err, true)
		return
	}
	res := PKCELoginResult{Provider: p.Name, IDToken: idToken, Nonce: data.Nonce, ReturnURL: data.ReturnURL}
	if p.Login.Complete != nil {
		if err := p.Login.Complete(w, r, res); err != nil {
			var ref *LoginRefusal
			if errors.As(err, &ref) {
				status := ref.Status
				if status < 400 || status > 599 {
					status = http.StatusBadRequest
				}
				oauthWriteError(w, ep, status, ref.Code, ref.Message)
				return
			}
			oauthWriteError(w, ep, http.StatusInternalServerError, "internal_error", "sign-in failed")
		}
		return
	}
	oauthWriteSuccess(w, ep)
}
