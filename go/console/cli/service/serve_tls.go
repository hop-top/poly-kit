package service

import (
	"context"
	"crypto/tls"
	"encoding/asn1"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cast"
	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"

	"hop.top/kit/go/console/cli"
	"hop.top/kit/go/console/cli/svcconfig"
	"hop.top/kit/go/core/xdg"
	"hop.top/kit/go/transport/api"
)

// Middleware blocks a kit HTTP listener's TLS reads, each under
// services.<svc>.<block> and, as a shared default, under
// services.all.<block>. Their keys are registered in svcconfig.
const (
	tlsBlock      = "tls"
	tlsACMEBlock  = "tls.acme"
	authBlock     = "auth"
	authMTLSBlock = "auth.mtls"
	authPeerBlock = "auth.peer"
)

// AuthModeMTLS is the services.<svc>.auth.mode value that makes the
// client certificate the listener's credential.
const AuthModeMTLS = "mtls"

// AuthModePeer is the services.socket.auth.mode value that makes the
// Unix socket peer's kernel-reported credentials the caller's
// identity. Only the socket service has a peer to ask.
const AuthModePeer = "peer"

// ServeTLS is the resolved TLS and authentication setting of one kit
// HTTP listener — services.<svc>.tls and services.<svc>.auth — and the
// one place such a listener starts serving. The zero value and nil
// serve plain HTTP and select no verifier.
//
// The api service and the services in go/console/cli/rpcserve and
// go/console/cli/mcpserve resolve one in Validate, so a bad
// certificate is a usage error at exit 2, and again at start.
type ServeTLS struct {
	config     *tls.Config
	clientAuth api.AuthFunc
	bearer     api.AuthFunc
	// apiKeys is the auth.mode: apikey verifier, whose store Serve
	// closes when serving ends.
	apiKeys *apiKeyVerifier
	// session is the auth.mode: session setting, whose store Serve
	// closes when serving ends.
	session *sessionAuth
	// resource describes the listener as an OAuth protected resource,
	// nil when the bearer mode names no authorization server or no
	// URL audience.
	resource *api.ProtectedResource
	// files is what is read from files and reloaded when they change;
	// nil when nothing is (certificates from ACME, no auth.mtls).
	files *tlsFiles
	// root and svc name the listener for the handshake log and its
	// refusal count.
	root *cli.Root
	svc  string
}

// ProtectedResource describes the listener as an OAuth 2.0 protected
// resource (RFC 9728), for the metadata document and the 401
// challenge that names it: under jwt, jwks or oidc, when the mode
// names an authorization server (oidc's issuer, or the block's
// issuer) and an audience that is an absolute URL — the resource, the
// first such audience. Nil otherwise.
func (t *ServeTLS) ProtectedResource() *api.ProtectedResource {
	if t == nil {
		return nil
	}
	return t.resource
}

// LoginSurface is the api surface serving the sign-in routes of
// auth.mode: session; nil under any other mode.
func (t *ServeTLS) LoginSurface() Surface {
	if t == nil || t.session == nil {
		return nil
	}
	return loginSurface{cfg: t.session.login, states: t.session.states}
}

// CheckSessionTransport refuses auth.mode: session on a plaintext
// listener beyond loopback: the session cookie would cross the network in
// the clear. TLS on the listener, or auth.session.secure_cookie: true
// behind a TLS-terminating proxy, lifts it. Any other mode is not asked.
func (t *ServeTLS) CheckSessionTransport(addr string) error {
	if t == nil || t.session == nil || t.session.secure || isLoopbackAddr(addr) {
		return nil
	}
	return fmt.Errorf("addr: %q is not a loopback address and auth.mode %q would send its session cookie in "+
		"plaintext; serve TLS (tls.cert_file and tls.key_file, or tls.acme), or set auth.session.secure_cookie: true "+
		"behind a TLS-terminating proxy", addr, AuthModeSession)
}

// Enabled reports whether the listener speaks TLS.
func (t *ServeTLS) Enabled() bool { return t != nil && t.config != nil }

// Scheme is "https" when the listener speaks TLS, else "http".
func (t *ServeTLS) Scheme() string {
	if t.Enabled() {
		return "https"
	}
	return "http"
}

// ClientCertAuth is the verifier auth.mode: mtls configures, nil
// under any other mode.
func (t *ServeTLS) ClientCertAuth() api.AuthFunc {
	if t == nil {
		return nil
	}
	return t.clientAuth
}

// Auth is the verifier auth.mode selects: the client certificate under
// mtls, the bearer token under jwt, jwks and oidc, the API key under
// apikey; nil when the mode is unset. A service installs it where it installs its code AuthFunc
// (APIConfig.Auth, rpcserve.Config.Auth, mcpserve.Config.Auth), and in
// its place: a configured mode wins, and the code AuthFunc applies
// only while auth.mode is unset.
func (t *ServeTLS) Auth() api.AuthFunc {
	if t == nil {
		return nil
	}
	if t.clientAuth != nil {
		return t.clientAuth
	}
	return t.bearer
}

// Serve serves srv on ln, over TLS when t is enabled, else plain.
//
// Over TLS it offers HTTP/2 and HTTP/1.1 by ALPN — replacing any
// unencrypted HTTP/2 (h2c) srv was built with, which a TLS listener
// never negotiates — and records each connection in its requests'
// context (api.TLSConnContext), so a verifier handed a synthetic
// request still finds the client certificate.
//
// When serving ends it releases what the verifier holds open: the API
// key store under auth.mode: apikey.
//
// A failed handshake is taken off srv's ErrorLog: it is logged at
// debug, rate-limited, and counted as the tls_handshake refusal by a
// linked provider that implements [ServeHTTPRefusals]. Certificate,
// CA and revocation files are watched while it serves, and a new
// handshake is served with them once they change and load (see
// [ResolveServeTLS]); a connection already open keeps the certificate
// it was established with.
func (t *ServeTLS) Serve(srv *http.Server, ln net.Listener) error {
	if t != nil && t.apiKeys != nil {
		defer func() { _ = t.apiKeys.Close() }()
	}
	if t != nil && t.session != nil {
		defer func() { _ = t.session.kv.Close() }()
	}
	if !t.Enabled() {
		return srv.Serve(ln)
	}
	logger := serveListenerLogger(t.root)
	hs := newHandshakeLog(t.root, t.svc, logger)
	srv.ErrorLog = api.HandshakeErrorLog(srv.ErrorLog, hs.failed)
	if t.files != nil {
		t.files.warnStale(logger)
		defer t.files.watch(logger)()
	}
	srv.TLSConfig = t.config.Clone()
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetHTTP2(true)
	srv.Protocols = protocols
	prev := srv.ConnContext
	srv.ConnContext = func(ctx context.Context, c net.Conn) context.Context {
		if prev != nil {
			ctx = prev(ctx, c)
		}
		return api.TLSConnContext(ctx, c)
	}
	return srv.ServeTLS(ln, "", "")
}

// ResolveServeTLS resolves the TLS and authentication setting of
// service svc's HTTP listener from services.<svc>.tls,
// services.<svc>.auth and their services.all defaults. Every refusal
// names the key at fault.
//
// auth.mode: peer belongs to the socket service: set under svc it is
// refused, and a services.all auth.mode of peer is a default for the
// socket that an HTTP listener does not read. The auth.peer block is
// registered for the socket alone, so serve validation refuses it
// under svc before this runs.
//
// TLS is on when tls.enabled is true, or unset and a certificate
// source is configured: cert_file and key_file, or tls.acme. The
// minimum version is TLS 1.2. auth.mode: mtls needs TLS on and
// auth.mtls.ca_file; it asks each client for a certificate, fails the
// handshake on one the CA bundle does not verify, and leaves a
// request that presented none to the verifier, which refuses it as
// unauthenticated — so health probes still answer, and the refusal
// is audited like any other. auth.mtls.crl_file, when set, also fails
// the handshake of a certificate its revocation lists name.
//
// auth.mode: jwt, jwks or oidc selects a bearer-token verifier from
// go/transport/authn, configured by auth.jwt, auth.jwks or auth.oidc;
// it needs no TLS of the listener, though a bearer token sent in
// plaintext beyond loopback can be replayed by anyone who sees it.
// A key of a mode's block set under another mode is refused.
//
// The files — cert_file and key_file, ca_file, crl_file — are read
// here, and a set that does not load is refused, naming the key. While
// [ServeTLS.Serve] runs they are read again whenever their directories
// change; a set that loads replaces the one in force for every new
// handshake, and one that does not is logged and ignored. ACME renews
// its own certificates and is not watched.
func ResolveServeTLS(r *cli.Root, svc string) (*ServeTLS, error) {
	if r == nil || r.Viper == nil {
		return &ServeTLS{}, nil
	}
	cfg := svcconfig.New(r.Viper)
	for _, b := range []string{tlsBlock, tlsACMEBlock} {
		if err := cfg.ValidateBlock(b, svc, svcconfig.Shared); err != nil {
			return nil, err
		}
	}
	res, mode, modeKey, err := resolveAuthMode(cfg, svc)
	if err != nil {
		return nil, err
	}

	tc, files, err := res.tlsConfig(r.Config.Name)
	if err != nil {
		return nil, err
	}
	if mode != AuthModeMTLS {
		t := &ServeTLS{root: r, svc: svc}
		if tc != nil {
			if t, err = res.serveTLS(r, tc, files, nil); err != nil {
				return nil, err
			}
		}
		if mode == AuthModeAPIKey {
			cfg, err := res.apiKeyStoreConfig(r)
			if err != nil {
				return nil, err
			}
			t.apiKeys = &apiKeyVerifier{cfg: cfg, check: tokenCheck(r)}
			t.bearer = t.apiKeys.AuthFunc()
			return t, nil
		}
		if mode == AuthModeSession {
			sa, err := res.sessionAuth(r, t.Enabled())
			if err != nil {
				return nil, err
			}
			t.session, t.bearer = sa, sa.chain
			return t, nil
		}
		if mode != "" {
			v, err := res.bearerVerifier(r, mode)
			if err != nil {
				return nil, err
			}
			t.bearer = v.AuthFunc()
			t.resource = res.protectedResource(mode)
		}
		return t, nil
	}
	if tc == nil {
		return nil, fmt.Errorf("%s: %q needs TLS; set %s and %s, or %s",
			modeKey, AuthModeMTLS,
			svcconfig.Key(svc, tlsBlock, "cert_file"), svcconfig.Key(svc, tlsBlock, "key_file"),
			svcconfig.Key(svc, tlsACMEBlock, "domains"))
	}
	verify, err := res.mtls(files)
	if err != nil {
		return nil, err
	}
	tc.ClientAuth = tls.VerifyClientCertIfGiven
	return res.serveTLS(r, tc, files, api.ClientCertAuth(verify))
}

// serveTLS completes the setting from the resolved configuration tc
// and the files it reads. With no file to read (ACME, no auth.mtls),
// tc is served as it is. Otherwise tc becomes the template of every
// snapshot the files load into, and the listener's own configuration
// hands each handshake the latest one.
func (t tlsResolver) serveTLS(r *cli.Root, tc *tls.Config, files *tlsFiles, verify api.AuthFunc) (*ServeTLS, error) {
	st := &ServeTLS{config: tc, clientAuth: verify, root: r, svc: t.svc}
	if files.certFile == "" && files.caFile == "" {
		return st, nil
	}
	// The snapshot a handshake is served with replaces the listener's
	// configuration whole, ALPN protocols included, so it carries the
	// ones http.Server would add to the listener's: HTTP/2 and
	// HTTP/1.1, after any of the template's own.
	tc.NextProtos = slices.Clone(tc.NextProtos)
	for _, p := range []string{"h2", "http/1.1"} {
		if !slices.Contains(tc.NextProtos, p) {
			tc.NextProtos = append(tc.NextProtos, p)
		}
	}
	files.svc = t.svc
	files.template = tc
	snap, err := files.load()
	if err != nil {
		return nil, err
	}
	files.current.Store(snap)
	st.files = files
	st.config = &tls.Config{
		MinVersion:         tc.MinVersion,
		NextProtos:         tc.NextProtos,
		GetConfigForClient: files.configForClient,
	}
	return st, nil
}

// tlsResolver reads one service's tls and auth keys.
type tlsResolver struct {
	cfg svcconfig.Resolver
	svc string
}

// anySet returns the configured key of the first of keys set under
// block, for svc or services.all, and "" when none is.
func (t tlsResolver) anySet(block string, keys ...string) string {
	for _, key := range keys {
		if _, k, ok := t.cfg.Lookup(t.svc, block, key); ok {
			return k
		}
	}
	return ""
}

func (t tlsResolver) str(block, key string) (string, string) {
	raw, k, ok := t.cfg.Lookup(t.svc, block, key)
	if !ok {
		return "", svcconfig.Key(t.svc, block, key)
	}
	return strings.TrimSpace(cast.ToString(raw)), k
}

func (t tlsResolver) boolean(block, key string) (val, set bool, err error) {
	raw, k, ok := t.cfg.Lookup(t.svc, block, key)
	if !ok {
		return false, false, nil
	}
	b, err := boolValue(raw)
	if err != nil {
		return false, true, fmt.Errorf("%s: %w", k, err)
	}
	return b, true, nil
}

func (t tlsResolver) list(block, key string) []string {
	raw, _, ok := t.cfg.Lookup(t.svc, block, key)
	if !ok {
		return nil
	}
	var out []string
	for _, s := range cast.ToStringSlice(raw) {
		out = append(out, strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' })...)
	}
	return out
}

// tlsConfig is the server configuration, nil when TLS is off, and the
// files it reads: the certificate and key when they come from files
// (loaded by [tlsFiles.load], not here).
func (t tlsResolver) tlsConfig(tool string) (*tls.Config, *tlsFiles, error) {
	certFile, certKey := t.str(tlsBlock, "cert_file")
	keyFile, keyKey := t.str(tlsBlock, "key_file")
	domains := t.list(tlsACMEBlock, "domains")
	acmeOn, acmeSet, err := t.boolean(tlsACMEBlock, "enabled")
	if err != nil {
		return nil, nil, err
	}
	if !acmeSet {
		acmeOn = len(domains) > 0
	}
	files := certFile != "" || keyFile != ""

	on, set, err := t.boolean(tlsBlock, "enabled")
	if err != nil {
		return nil, nil, err
	}
	if !set {
		on = files || acmeOn
	}
	if !on {
		return nil, nil, nil
	}
	enabledKey := svcconfig.Key(t.svc, tlsBlock, "enabled")
	switch {
	case files && acmeOn:
		return nil, nil, fmt.Errorf("%s: both cert_file/key_file and tls.acme are set; use one certificate source",
			svcconfig.Key(t.svc, tlsBlock, ""))
	case !files && !acmeOn:
		return nil, nil, fmt.Errorf("%s: TLS is on but has no certificate; set %s and %s, or %s",
			enabledKey, certKey, keyKey, svcconfig.Key(t.svc, tlsACMEBlock, "domains"))
	}

	minVersion, err := t.minVersion()
	if err != nil {
		return nil, nil, err
	}
	if files {
		if certFile == "" || keyFile == "" {
			return nil, nil, fmt.Errorf("%s, %s: set both, or neither", certKey, keyKey)
		}
		return &tls.Config{MinVersion: minVersion},
			&tlsFiles{certFile: certFile, keyFile: keyFile, certKey: certKey, keyKey: keyKey}, nil
	}

	domainsKey := svcconfig.Key(t.svc, tlsACMEBlock, "domains")
	if len(domains) == 0 {
		return nil, nil, fmt.Errorf("%s: ACME is on but names no domain", domainsKey)
	}
	cacheDir, _ := t.str(tlsACMEBlock, "cache_dir")
	if cacheDir == "" {
		dir, err := xdg.RawStateDir(tool)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", svcconfig.Key(t.svc, tlsACMEBlock, "cache_dir"), err)
		}
		cacheDir = filepath.Join(dir, "acme")
	}
	email, _ := t.str(tlsACMEBlock, "email")
	m := &autocert.Manager{
		Prompt:     autocert.AcceptTOS,
		Cache:      autocert.DirCache(cacheDir),
		HostPolicy: autocert.HostWhitelist(domains...),
		Email:      email,
	}
	if dirURL, _ := t.str(tlsACMEBlock, "directory_url"); dirURL != "" {
		m.Client = &acme.Client{DirectoryURL: dirURL}
	}
	tc := m.TLSConfig()
	tc.MinVersion = minVersion
	return tc, &tlsFiles{}, nil
}

// minVersion resolves tls.min_version: "1.2" (the default) or "1.3".
func (t tlsResolver) minVersion() (uint16, error) {
	v, k := t.str(tlsBlock, "min_version")
	switch v {
	case "", "1.2":
		return tls.VersionTLS12, nil
	case "1.3":
		return tls.VersionTLS13, nil
	}
	return 0, fmt.Errorf("%s: %q is not a supported version; use \"1.2\" or \"1.3\"", k, v)
}

// mtls resolves the auth.mtls block into files and the verifier's
// configuration: the CA bundle client certificates must chain to, the
// revocation lists they are checked against, and where the identity
// is read from. The files are read by [tlsFiles.load], not here.
func (t tlsResolver) mtls(files *tlsFiles) (api.ClientCertConfig, error) {
	var verify api.ClientCertConfig
	caFile, caKey := t.str(authMTLSBlock, "ca_file")
	if caFile == "" {
		return verify, fmt.Errorf("%s: auth.mode %q needs the CA bundle client certificates chain to",
			caKey, AuthModeMTLS)
	}
	files.caFile, files.caKey = caFile, caKey
	files.crlFile, files.crlKey = t.str(authMTLSBlock, "crl_file")

	principal, pKey := t.str(authMTLSBlock, "principal")
	principal = strings.ToLower(principal)
	if principal != "" && !slices.Contains(api.PrincipalSources, principal) {
		return verify, fmt.Errorf("%s: unknown source %q; use one of %s",
			pKey, principal, strings.Join(api.PrincipalSources, ", "))
	}
	verify.Principal = principal

	oid, oidKey := t.str(authMTLSBlock, "tenant_oid")
	pattern, patKey := t.str(authMTLSBlock, "tenant_san_pattern")
	if oid != "" && pattern != "" {
		return verify, fmt.Errorf("%s, %s: set one tenant source, not both", oidKey, patKey)
	}
	var err error
	if oid != "" {
		if verify.TenantOID, err = parseOID(oid); err != nil {
			return verify, fmt.Errorf("%s: %w", oidKey, err)
		}
	}
	if pattern != "" {
		if verify.TenantSAN, err = regexp.Compile(pattern); err != nil {
			return verify, fmt.Errorf("%s: %w", patKey, err)
		}
	}
	return verify, nil
}

// parseOID parses a dotted object identifier, "2.5.4.11".
func parseOID(s string) (asn1.ObjectIdentifier, error) {
	parts := strings.Split(s, ".")
	if len(parts) < 2 {
		return nil, fmt.Errorf("%q is not a dotted object identifier", s)
	}
	oid := make(asn1.ObjectIdentifier, len(parts))
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("%q is not a dotted object identifier", s)
		}
		oid[i] = n
	}
	return oid, nil
}
