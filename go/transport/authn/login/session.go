package login

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/alexedwards/scs/v2/memstore"

	"hop.top/kit/go/transport/api"
)

// Session lifetime defaults.
const (
	// DefaultIdleTTL is how long a session lives without a request.
	DefaultIdleTTL = 30 * time.Minute
	// DefaultAbsoluteTTL is how long a session lives at most, however
	// active: a stolen cookie does not stay good for ever.
	DefaultAbsoluteTTL = 12 * time.Hour
	// tokenBytes is the entropy of a CSRF token; scs sizes its own ids.
	tokenBytes = 32
	// idLen is the length of a scs session token: 32 bytes, base64url.
	idLen = 43

	keyClaims   = "claims"
	keyCSRF     = "csrf"
	keySignedIn = "signed_in" // unix nanoseconds; the absolute lifetime counts from it
)

// Errors a session lookup returns, for errors.Is.
var (
	// ErrNoSession is a request that carries no session cookie.
	ErrNoSession = errors.New("login: no session")
	// ErrInvalidSession is a cookie that names no live session: unknown,
	// signed out, idle too long or past its absolute lifetime.
	ErrInvalidSession = errors.New("login: invalid session")
	// ErrCSRF is a cookie-authenticated write without the session's CSRF
	// token.
	ErrCSRF = errors.New("login: CSRF token required")
)

// Session is what the server keeps for a signed-in browser. The browser
// holds only an opaque random id; the record, and the claims in it, never
// leave the server. It holds no provider tokens: the ID token was checked
// and dropped at the callback.
type Session struct {
	// Claims are what every request of the session authenticates as.
	Claims api.Claims
	// CSRF is the token a cookie-authenticated write must send in
	// [CSRFHeader].
	CSRF string
	// Expires is when the session ends if it sees no further request,
	// cut short by the absolute lifetime.
	Expires time.Time
}

// SessionStore is where scs keeps session records: Find, Commit and
// Delete over opaque bytes, each record expiring at the time given. It is
// scs's own interface, so any scs store qualifies: [NewKVSessionStore] for
// kit's kv backends (sqlite, badger), or one of scs's postgresstore,
// mysqlstore or redisstore for a setup that outgrows a file. Stores that
// also implement scs.CtxStore receive the request's context.
//
// Tokens reach the store hashed (the SessionManager is configured with
// HashTokenInStore), so a copy of the store holds no cookie anyone could
// present.
type SessionStore = scs.Store

// SessionConfig configures [Sessions].
type SessionConfig struct {
	// Store keeps the records. Required.
	Store SessionStore
	// IdleTTL is how long a session lives without a request; zero means
	// [DefaultIdleTTL].
	IdleTTL time.Duration
	// AbsoluteTTL is a session's lifetime at most, counted from sign-in:
	// rotating the id does not restart it. Zero means
	// [DefaultAbsoluteTTL].
	AbsoluteTTL time.Duration
	// Secure serves the cookie under the __Host- prefix with the Secure
	// attribute: set it whenever the browser reaches the service over
	// TLS, including behind a TLS-terminating proxy. Off, the cookie is
	// plain, for http on loopback.
	Secure bool
}

// Sessions issues, finds, rotates and ends sessions, and reads them from
// requests ([Sessions.AuthFunc]). The cookie, the two lifetimes, token
// renewal and destruction are scs's; kit adds the per-session CSRF token
// and the [api.Claims] the session stands for.
type Sessions struct {
	m        *scs.SessionManager
	idle     time.Duration
	absolute time.Duration
	secure   bool
}

// NewSessions returns the session manager for cfg.
func NewSessions(cfg SessionConfig) (*Sessions, error) {
	if cfg.Store == nil {
		return nil, errors.New("login: sessions need a store")
	}
	s := &Sessions{idle: cfg.IdleTTL, absolute: cfg.AbsoluteTTL, secure: cfg.Secure}
	if s.idle < 0 || s.absolute < 0 {
		return nil, errors.New("login: session lifetimes must not be negative")
	}
	if s.idle == 0 {
		s.idle = DefaultIdleTTL
	}
	if s.absolute == 0 {
		s.absolute = DefaultAbsoluteTTL
	}
	if s.idle > s.absolute {
		return nil, fmt.Errorf("login: idle lifetime %s exceeds the absolute lifetime %s", s.idle, s.absolute)
	}
	m := scs.New()
	m.Store = cfg.Store
	m.IdleTimeout, m.Lifetime = s.idle, s.absolute
	m.HashTokenInStore = true
	m.Cookie.Name = s.CookieName()
	m.Cookie.Secure = s.secure
	m.Cookie.HttpOnly = true
	m.Cookie.SameSite = http.SameSiteLaxMode
	m.Cookie.Path = "/"
	m.Cookie.Persist = true
	s.m = m
	return s, nil
}

// Create starts a session for claims under a fresh id.
func (s *Sessions) Create(ctx context.Context, claims api.Claims) (id string, sess Session, err error) {
	return s.start(ctx, "", claims)
}

// start begins a session for claims. When old is an id the browser came
// with, its record is renewed rather than adopted: the old id is deleted and
// a fresh one issued, with none of the old data, so a cookie planted before
// the sign-in is dead after it (session fixation).
func (s *Sessions) start(ctx context.Context, old string, claims api.Claims) (string, Session, error) {
	if !validID(old) {
		old = ""
	}
	c, err := s.m.Load(ctx, old)
	if err != nil {
		return "", Session{}, fmt.Errorf("login: load session: %w", err)
	}
	// The record holds nothing but the two keys save writes, so a renewed
	// token carries nothing of the old session over.
	if err := s.m.RenewToken(c); err != nil {
		return "", Session{}, fmt.Errorf("login: renew session: %w", err)
	}
	csrf, err := randomToken()
	if err != nil {
		return "", Session{}, err
	}
	s.m.Put(c, keySignedIn, time.Now().UnixNano())
	return s.save(c, Session{Claims: claims, CSRF: csrf})
}

// save writes the session into c and commits it.
func (s *Sessions) save(c context.Context, sess Session) (string, Session, error) {
	raw, err := json.Marshal(sess.Claims)
	if err != nil {
		return "", Session{}, err
	}
	s.m.Put(c, keyClaims, string(raw))
	s.m.Put(c, keyCSRF, sess.CSRF)
	id, expiry, err := s.m.Commit(c)
	if err != nil {
		return "", Session{}, fmt.Errorf("login: store session: %w", err)
	}
	sess.Expires = s.capped(c, expiry)
	return id, sess, nil
}

// signInDeadline is when the session ends however active: sign-in plus
// the absolute lifetime. scs restarts its own lifetime when it renews a
// token, so the sign-in time travels in the record.
func (s *Sessions) signInDeadline(c context.Context) time.Time {
	return time.Unix(0, s.m.GetInt64(c, keySignedIn)).Add(s.absolute)
}

// capped is expiry, cut short by the sign-in deadline.
func (s *Sessions) capped(c context.Context, expiry time.Time) time.Time {
	if d := s.signInDeadline(c); d.Before(expiry) {
		return d
	}
	return expiry
}

// open loads the live session under id.
func (s *Sessions) open(ctx context.Context, id string) (context.Context, Session, error) {
	if !validID(id) {
		return nil, Session{}, ErrInvalidSession
	}
	c, err := s.m.Load(ctx, id)
	if err != nil {
		return nil, Session{}, fmt.Errorf("login: read session: %w", err)
	}
	raw := s.m.GetString(c, keyClaims)
	if raw == "" {
		return nil, Session{}, ErrInvalidSession
	}
	// The store drops a record at its expiry; the absolute deadline is in
	// the record too, so a store that is late about it does not extend it.
	if now := time.Now(); !now.Before(s.m.Deadline(c)) || !now.Before(s.signInDeadline(c)) {
		_ = s.m.Destroy(c)
		return nil, Session{}, ErrInvalidSession
	}
	var sess Session
	if err := json.Unmarshal([]byte(raw), &sess.Claims); err != nil {
		return nil, Session{}, ErrInvalidSession
	}
	sess.CSRF = s.m.GetString(c, keyCSRF)
	return c, sess, nil
}

// Lookup returns the live session under id and counts the call as
// activity: the idle lifetime restarts. A session idle too long or past its
// absolute lifetime reads as [ErrInvalidSession].
func (s *Sessions) Lookup(ctx context.Context, id string) (Session, error) {
	c, sess, err := s.open(ctx, id)
	if err != nil {
		return Session{}, err
	}
	// A failed touch does not fail the request: the record is still good,
	// and the next one tries again.
	if _, expiry, err := s.m.Commit(c); err == nil {
		sess.Expires = s.capped(c, expiry)
	}
	return sess, nil
}

// Rotate moves the session under id to a fresh id, with a fresh CSRF token,
// and deletes the old record: the old cookie is dead the moment the new one
// exists. Call it when the session's privilege changes (a role granted, a
// step-up), so an id seen before the change buys nothing after it. A non-nil
// claims replaces the session's claims. The absolute lifetime still counts
// from sign-in.
func (s *Sessions) Rotate(ctx context.Context, id string, claims *api.Claims) (string, Session, error) {
	c, sess, err := s.open(ctx, id)
	if err != nil {
		return "", Session{}, err
	}
	if err := s.m.RenewToken(c); err != nil {
		return "", Session{}, fmt.Errorf("login: renew session: %w", err)
	}
	if claims != nil {
		sess.Claims = *claims
	}
	if sess.CSRF, err = randomToken(); err != nil {
		return "", Session{}, err
	}
	return s.save(c, sess)
}

// Delete ends the session under id: its record is removed, so the cookie
// buys nothing even if the browser keeps it. Ending an ended session is not
// an error.
func (s *Sessions) Delete(ctx context.Context, id string) error {
	if !validID(id) {
		return nil
	}
	c, err := s.m.Load(ctx, id)
	if err != nil {
		return err
	}
	return s.m.Destroy(c)
}

// randomToken is tokenBytes of randomness, URL-safe base64.
func randomToken() (string, error) {
	var b [tokenBytes]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("login: random: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

// validID reports whether id has the shape of a scs session token, so
// garbage in a cookie never reaches the store.
func validID(id string) bool {
	if len(id) != idLen {
		return false
	}
	for _, c := range id {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' {
			continue
		}
		return false
	}
	return true
}

// NewMemorySessionStore returns a process-local [SessionStore], for tests
// and single-process tools that do not mind signing everyone out on
// restart. It runs no background goroutine; expired records are skipped on
// read.
func NewMemorySessionStore() *memstore.MemStore {
	return memstore.NewWithCleanupInterval(0)
}
