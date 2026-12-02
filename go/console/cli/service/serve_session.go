package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/alexedwards/scs/v2"

	"hop.top/kit/go/console/cli"
	"hop.top/kit/go/console/cli/svcconfig"
	"hop.top/kit/go/storage/kv"
	"hop.top/kit/go/transport/api"
	"hop.top/kit/go/transport/authn"
	"hop.top/kit/go/transport/authn/login"
	"hop.top/kit/go/transport/cmdsurface"
)

// AuthModeSession is the services.<svc>.auth.mode value that signs a
// person in through an OpenID Connect provider and holds the result as a
// server-side session. The api service serves the sign-in routes; every
// served surface (api, mcp, rpc) accepts the session cookie, then a bearer
// token of the same issuer, as one chain. A cookie-authenticated write
// needs the session's CSRF token on every surface.
const AuthModeSession = "session"

const authSessionBlock = "auth.session"

// SessionsConfig is the code default for the session store, which
// services.<svc>.auth.session overrides key by key. It mirrors
// [APIKeysConfig].
type SessionsConfig struct {
	// Backend is the kv backend; empty means [DefaultAPIKeyBackend], the
	// one default every served credential store has. Its driver must be
	// imported.
	Backend string
	// Path is the store's file (sqlite) or directory (badger); empty
	// means <data dir>/<tool>/sessions.db.
	Path string
	// Store, when set, keeps the session records instead of the kv
	// backend: any scs store, such as scs's postgresstore, mysqlstore or
	// redisstore for a setup of several hosts. The sign-in state (minutes
	// old, single use) still lives in the kv file store.
	Store scs.Store
}

// WithSessions sets the code default of the session store. It is
// optional: auth.mode: session with nothing else stores sessions in
// sqlite under the tool's data directory.
func WithSessions(cfg SessionsConfig) func(*cli.Root) {
	return func(r *cli.Root) { stateOf(r).sessionsCfg = &cfg }
}

// sessionAuth is what auth.mode: session builds: the chain every surface
// authenticates with, and the routes the api service serves.
type sessionAuth struct {
	chain api.AuthFunc
	login login.Config
	// states and kv hold the sign-in state and, by default, the session
	// records; kv is closed when serving ends.
	states *login.KVStateStore
	kv     *lazyKV
	// secure is whether the cookie is Secure: the listener speaks TLS, or
	// auth.session.secure_cookie says a proxy does.
	secure bool
}

// sessionStoreConfig resolves the kv file the session records and sign-in
// state live in, as apiKeyStoreConfig does for API keys.
func (t tlsResolver) sessionStoreConfig(r *cli.Root) (kv.Config, scs.Store, error) {
	spec := fileStoreSpec{block: authSessionBlock, file: "sessions.db", what: "sessions"}
	var custom scs.Store
	if st, ok := lookup(r); ok && st.sessionsCfg != nil {
		spec.codeBackend, spec.codePath = st.sessionsCfg.Backend, st.sessionsCfg.Path
		custom = st.sessionsCfg.Store
	}
	cfg, err := t.fileStoreConfig(r, spec)
	return cfg, custom, err
}

// sessionAuth builds the session mode from services.<svc>.auth.session.
// It opens and fetches nothing: the store opens on the first request and
// the provider's documents are fetched on the first sign-in.
func (t tlsResolver) sessionAuth(r *cli.Root, tlsOn bool) (*sessionAuth, error) {
	key := func(k string) string { return svcconfig.Key(t.svc, authSessionBlock, k) }
	issuer, _ := t.str(authSessionBlock, "issuer")
	clientID, _ := t.str(authSessionBlock, "client_id")
	redirect, _ := t.str(authSessionBlock, "redirect_url")
	switch {
	case issuer == "":
		return nil, fmt.Errorf("%s: auth.mode %q needs the provider's issuer URL", key("issuer"), AuthModeSession)
	case clientID == "":
		return nil, fmt.Errorf("%s: auth.mode %q needs the client id registered with the provider", key("client_id"), AuthModeSession)
	case redirect == "":
		return nil, fmt.Errorf("%s: auth.mode %q needs the callback URL registered with the provider "+
			"(https://<host>/oauth/login/callback)", key("redirect_url"), AuthModeSession)
	}
	if err := authn.CheckURL(issuer); err != nil {
		return nil, fmt.Errorf("%s: %w", key("issuer"), err)
	}
	secret := ""
	if f, k := t.str(authSessionBlock, "client_secret_file"); f != "" {
		raw, err := os.ReadFile(f)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		if secret = strings.TrimSpace(string(raw)); secret == "" {
			return nil, fmt.Errorf("%s: %s is empty", k, f)
		}
	}
	secureForced, _, err := t.boolean(authSessionBlock, "secure_cookie")
	if err != nil {
		return nil, err
	}
	checkIss, _, err := t.boolean(authSessionBlock, "check_response_issuer")
	if err != nil {
		return nil, err
	}
	idle, absolute, err := t.sessionTTLs()
	if err != nil {
		return nil, err
	}

	// One verifier for both halves: the ID token at the callback and the
	// bearer token of a client that already holds one. Both are issued by
	// this issuer to this client.
	opts, err := t.bearerOptions(authSessionBlock, false)
	if err != nil {
		return nil, err
	}
	opts.Audience = []string{clientID}
	opts.Check = tokenCheck(r)
	remote, err := t.remote(authSessionBlock)
	if err != nil {
		return nil, err
	}
	verifier, err := authn.NewOIDC(issuer, remote, opts)
	if err != nil {
		return nil, err
	}

	kvCfg, custom, err := t.sessionStoreConfig(r)
	if err != nil {
		return nil, err
	}
	lazy := &lazyKV{cfg: kvCfg}
	store := custom
	if store == nil {
		store = login.NewKVSessionStore(lazy)
	}
	secure := tlsOn || secureForced
	sessions, err := login.NewSessions(login.SessionConfig{
		Store: store, IdleTTL: idle, AbsoluteTTL: absolute, Secure: secure,
	})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", svcconfig.Key(t.svc, authSessionBlock, "idle_ttl"), err)
	}
	return &sessionAuth{
		chain: sessions.Chain(verifier.AuthFunc()),
		login: login.Config{
			Issuer: issuer, ClientID: clientID, ClientSecret: secret, RedirectURL: redirect,
			Scopes: t.list(authSessionBlock, "scopes"), ReturnOrigins: t.list(authSessionBlock, "return_origins"),
			Tenants: t.list(authSessionBlock, "tenants"), CheckResponseIssuer: checkIss,
			SecureCookie: secure, Verifier: verifier, Sessions: sessions,
		},
		states: login.NewKVStateStore(lazy),
		kv:     lazy,
		secure: secure,
	}, nil
}

// sessionTTLs reads the two lifetimes; zero means the login default.
func (t tlsResolver) sessionTTLs() (idle, absolute time.Duration, err error) {
	for _, k := range []struct {
		key string
		dst *time.Duration
	}{{"idle_ttl", &idle}, {"absolute_ttl", &absolute}} {
		d, set, err := t.duration(authSessionBlock, k.key)
		if err != nil {
			return 0, 0, err
		}
		if set && d <= 0 {
			return 0, 0, fmt.Errorf("%s: must be positive", svcconfig.Key(t.svc, authSessionBlock, k.key))
		}
		*k.dst = d
	}
	return idle, absolute, nil
}

// loginSurface serves the sign-in routes as a surface of the api service,
// so they are mounted by the service that owns the listener and pass the
// same guards; the ones that answer before a session exists, or read the
// cookie themselves, skip the bearer guard.
type loginSurface struct {
	cfg    login.Config
	states cmdsurface.PKCEDataStore
}

func (loginSurface) Name() string { return "login" }

func (l loginSurface) Mount(r *api.Router, _ api.ProjectionConfig) error {
	return login.Mount(r, l.cfg, l.states)
}

func (l loginSurface) PublicRoutes() []PublicRoute {
	var out []PublicRoute
	for _, r := range l.cfg.Routes() {
		out = append(out, PublicRoute{Method: r.Method, Path: r.Path})
	}
	return out
}

// lazyKV is a kv store opened on first use and closed once, as the API key
// store is: Validate and start both resolve the setting, and only the one
// that serves should hold a file open.
type lazyKV struct {
	cfg    kv.Config
	mu     sync.Mutex
	store  kv.TTLInserter
	closed bool
}

var errSessionStoreClosed = errors.New("service: session store closed")

func (l *lazyKV) open(ctx context.Context) (kv.TTLInserter, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil, errSessionStoreClosed
	}
	if l.store != nil {
		return l.store, nil
	}
	s, err := openFileStore(context.WithoutCancel(ctx), l.cfg)
	if err != nil {
		return nil, err
	}
	ins, ok := s.(kv.TTLInserter)
	if !ok {
		_ = s.Close()
		return nil, fmt.Errorf("service: kv backend %q cannot claim keys atomically", l.cfg.Backend)
	}
	l.store = ins
	return ins, nil
}

func (l *lazyKV) Put(ctx context.Context, key string, v []byte) error {
	s, err := l.open(ctx)
	if err != nil {
		return err
	}
	return s.Put(ctx, key, v)
}

func (l *lazyKV) Get(ctx context.Context, key string) ([]byte, bool, error) {
	s, err := l.open(ctx)
	if err != nil {
		return nil, false, err
	}
	return s.Get(ctx, key)
}

func (l *lazyKV) Delete(ctx context.Context, key string) error {
	s, err := l.open(ctx)
	if err != nil {
		return err
	}
	return s.Delete(ctx, key)
}

func (l *lazyKV) List(ctx context.Context, prefix string) ([]string, error) {
	s, err := l.open(ctx)
	if err != nil {
		return nil, err
	}
	return s.List(ctx, prefix)
}

func (l *lazyKV) PutWithTTL(ctx context.Context, key string, v []byte, ttl time.Duration) error {
	s, err := l.open(ctx)
	if err != nil {
		return err
	}
	return s.PutWithTTL(ctx, key, v, ttl)
}

func (l *lazyKV) PutIfAbsentWithTTL(ctx context.Context, key string, v []byte, ttl time.Duration) (bool, error) {
	s, err := l.open(ctx)
	if err != nil {
		return false, err
	}
	return s.PutIfAbsentWithTTL(ctx, key, v, ttl)
}

// Close closes the store once; later calls fail.
func (l *lazyKV) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closed = true
	if l.store == nil {
		return nil
	}
	err := l.store.Close()
	l.store = nil
	return err
}

var _ kv.TTLInserter = (*lazyKV)(nil)
