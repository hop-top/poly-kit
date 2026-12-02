package login

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alexedwards/scs/v2/memstore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/transport/api"
)

// countingStore counts the calls scs makes of the store.
type countingStore struct {
	SessionStore
	mu               sync.Mutex
	puts, gets, dels int
}

func (s *countingStore) Commit(token string, b []byte, e time.Time) error {
	s.mu.Lock()
	s.puts++
	s.mu.Unlock()
	return s.SessionStore.Commit(token, b, e)
}

func (s *countingStore) Find(token string) ([]byte, bool, error) {
	s.mu.Lock()
	s.gets++
	s.mu.Unlock()
	return s.SessionStore.Find(token)
}

func (s *countingStore) Delete(token string) error {
	s.mu.Lock()
	s.dels++
	s.mu.Unlock()
	return s.SessionStore.Delete(token)
}

func newTestSessions(t *testing.T, mod func(*SessionConfig)) (*Sessions, *countingStore) {
	t.Helper()
	st := &countingStore{SessionStore: NewMemorySessionStore()}
	cfg := SessionConfig{Store: st}
	if mod != nil {
		mod(&cfg)
	}
	s, err := NewSessions(cfg)
	require.NoError(t, err)
	return s, st
}

// records is how many sessions the memory store holds.
func records(st *countingStore) int {
	all, _ := st.SessionStore.(*memstore.MemStore).All()
	return len(all)
}

var alice = api.Claims{Subject: "alice", Tenant: "acme", Scopes: []string{"read"}, Method: "session"}

func TestSessions_CreateAndLookup(t *testing.T) {
	s, _ := newTestSessions(t, nil)
	id, sess, err := s.Create(context.Background(), alice)
	require.NoError(t, err)
	assert.Len(t, id, 43, "256 bits of randomness, base64url")
	assert.NotEmpty(t, sess.CSRF)
	assert.NotEqual(t, id, sess.CSRF)
	assert.WithinDuration(t, time.Now().Add(DefaultIdleTTL), sess.Expires, time.Minute)

	got, err := s.Lookup(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, alice, got.Claims)
	assert.Equal(t, sess.CSRF, got.CSRF)

	id2, _, err := s.Create(context.Background(), alice)
	require.NoError(t, err)
	assert.NotEqual(t, id, id2)
}

func TestSessions_TheStoreNeverSeesTheCookie(t *testing.T) {
	s, st := newTestSessions(t, nil)
	id, _, err := s.Create(context.Background(), alice)
	require.NoError(t, err)
	all, _ := st.SessionStore.(*memstore.MemStore).All()
	require.Len(t, all, 1)
	for k := range all {
		assert.NotEqual(t, id, k, "the record is keyed by the token's hash")
	}
}

func TestSessions_UnknownAndMalformedIDs(t *testing.T) {
	s, st := newTestSessions(t, nil)
	for _, id := range []string{"", "x", strings.Repeat("a", 43), strings.Repeat("a", 44), strings.Repeat("%", 43), "../etc/passwd"} {
		_, err := s.Lookup(context.Background(), id)
		assert.ErrorIs(t, err, ErrInvalidSession, "%q", id)
	}
	assert.Equal(t, 1, st.gets, "only the well-formed one reached the store")
	assert.Equal(t, 0, st.puts, "a lookup that finds nothing creates nothing")
}

func TestSessions_IdleExpiry(t *testing.T) {
	s, _ := newTestSessions(t, func(c *SessionConfig) { c.IdleTTL, c.AbsoluteTTL = time.Second, time.Hour })
	ctx := context.Background()
	id, _, err := s.Create(ctx, alice)
	require.NoError(t, err)

	// Activity keeps it alive past one idle period...
	for range 3 {
		time.Sleep(400 * time.Millisecond)
		_, err = s.Lookup(ctx, id)
		require.NoError(t, err)
	}
	// ...and silence ends it.
	time.Sleep(1300 * time.Millisecond)
	_, err = s.Lookup(ctx, id)
	assert.ErrorIs(t, err, ErrInvalidSession)
}

func TestSessions_AbsoluteExpiryHoldsDespiteActivity(t *testing.T) {
	s, _ := newTestSessions(t, func(c *SessionConfig) { c.IdleTTL, c.AbsoluteTTL = time.Second, 2*time.Second })
	ctx := context.Background()
	id, _, err := s.Create(ctx, alice)
	require.NoError(t, err)
	for range 3 { // 1.2s of steady use
		time.Sleep(400 * time.Millisecond)
		_, err = s.Lookup(ctx, id)
		require.NoError(t, err)
	}
	time.Sleep(900 * time.Millisecond)
	_, err = s.Lookup(ctx, id)
	assert.ErrorIs(t, err, ErrInvalidSession)
}

// TestSessions_RotationKeepsTheSignInDeadline pins that the absolute
// lifetime counts from sign-in: rotating the id (a privilege change)
// does not buy a stolen session a fresh one.
func TestSessions_RotationKeepsTheSignInDeadline(t *testing.T) {
	s, _ := newTestSessions(t, func(c *SessionConfig) { c.IdleTTL, c.AbsoluteTTL = 2*time.Second, 2*time.Second })
	ctx := context.Background()
	id, _, err := s.Create(ctx, alice)
	require.NoError(t, err)

	time.Sleep(1200 * time.Millisecond)
	id, sess, err := s.Rotate(ctx, id, nil)
	require.NoError(t, err)
	assert.False(t, sess.Expires.After(time.Now().Add(900*time.Millisecond)),
		"the rotated session reports the sign-in deadline: %s", time.Until(sess.Expires))

	time.Sleep(1100 * time.Millisecond) // 2.3s after sign-in, 1.1s after rotation
	_, err = s.Lookup(ctx, id)
	assert.ErrorIs(t, err, ErrInvalidSession, "past the absolute lifetime counted from sign-in")
}

func TestSessions_RecordExpiryNeverPastTheAbsoluteLifetime(t *testing.T) {
	s, _ := newTestSessions(t, func(c *SessionConfig) { c.IdleTTL, c.AbsoluteTTL = time.Hour, 2*time.Hour })
	_, sess, err := s.Create(context.Background(), alice)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(time.Hour), sess.Expires, time.Minute)

	s2, _ := newTestSessions(t, func(c *SessionConfig) { c.IdleTTL, c.AbsoluteTTL = time.Hour, time.Hour })
	_, sess, err = s2.Create(context.Background(), alice)
	require.NoError(t, err)
	assert.False(t, sess.Expires.After(time.Now().Add(time.Hour)))
}

func TestSessions_RotateRetiresTheOldID(t *testing.T) {
	s, st := newTestSessions(t, nil)
	ctx := context.Background()
	oldID, before, err := s.Create(ctx, alice)
	require.NoError(t, err)

	admin := alice
	admin.Scopes = []string{"read", "admin"}
	newID, after, err := s.Rotate(ctx, oldID, &admin)
	require.NoError(t, err)
	assert.NotEqual(t, oldID, newID)
	assert.NotEqual(t, before.CSRF, after.CSRF, "the CSRF token rotates with the id")

	_, err = s.Lookup(ctx, oldID)
	assert.ErrorIs(t, err, ErrInvalidSession, "the id seen before the change is dead")
	got, err := s.Lookup(ctx, newID)
	require.NoError(t, err)
	assert.Equal(t, admin, got.Claims)
	assert.Equal(t, 1, records(st))
}

func TestSessions_RotateKeepsClaimsWhenNoneGiven(t *testing.T) {
	s, _ := newTestSessions(t, nil)
	ctx := context.Background()
	oldID, _, err := s.Create(ctx, alice)
	require.NoError(t, err)
	newID, _, err := s.Rotate(ctx, oldID, nil)
	require.NoError(t, err)
	got, err := s.Lookup(ctx, newID)
	require.NoError(t, err)
	assert.Equal(t, alice, got.Claims)
}

func TestSessions_RotateOfADeadSessionFails(t *testing.T) {
	s, _ := newTestSessions(t, nil)
	_, _, err := s.Rotate(context.Background(), strings.Repeat("a", 43), nil)
	assert.ErrorIs(t, err, ErrInvalidSession)
}

func TestSessions_DeleteEndsTheSession(t *testing.T) {
	s, st := newTestSessions(t, nil)
	ctx := context.Background()
	id, _, err := s.Create(ctx, alice)
	require.NoError(t, err)
	require.NoError(t, s.Delete(ctx, id))
	_, err = s.Lookup(ctx, id)
	assert.ErrorIs(t, err, ErrInvalidSession)
	assert.Equal(t, 0, records(st))
	assert.NoError(t, s.Delete(ctx, id), "ending an ended session is not an error")
}

func TestSessions_StartRenewsAnAdoptedID(t *testing.T) {
	// A sign-in on a browser that already holds a session: the old id is
	// dead and nothing of the old record carries over.
	s, st := newTestSessions(t, nil)
	ctx := context.Background()
	oldID, _, err := s.Create(ctx, api.Claims{Subject: "previous", Scopes: []string{"admin"}})
	require.NoError(t, err)
	newID, sess, err := s.start(ctx, oldID, alice)
	require.NoError(t, err)
	assert.NotEqual(t, oldID, newID)
	assert.Equal(t, alice, sess.Claims)
	_, err = s.Lookup(ctx, oldID)
	assert.ErrorIs(t, err, ErrInvalidSession)
	assert.Equal(t, 1, records(st))
}

func TestNewSessions_Refusals(t *testing.T) {
	_, err := NewSessions(SessionConfig{})
	assert.Error(t, err, "no store")
	_, err = NewSessions(SessionConfig{Store: NewMemorySessionStore(), IdleTTL: time.Hour, AbsoluteTTL: time.Minute})
	assert.Error(t, err, "idle longer than absolute")
	_, err = NewSessions(SessionConfig{Store: NewMemorySessionStore(), IdleTTL: -time.Second})
	assert.Error(t, err, "negative")
	s, err := NewSessions(SessionConfig{Store: NewMemorySessionStore()})
	require.NoError(t, err)
	assert.Equal(t, DefaultIdleTTL, s.idle)
	assert.Equal(t, DefaultAbsoluteTTL, s.absolute)
}

// request builds a request carrying the session cookie.
func request(s *Sessions, method, id string, hdr map[string]string) *http.Request {
	r := httptest.NewRequest(method, "/x", nil)
	if id != "" {
		r.AddCookie(&http.Cookie{Name: s.CookieName(), Value: id})
	}
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	return r
}

func TestAuthFunc_ReadsTheCookie(t *testing.T) {
	s, _ := newTestSessions(t, nil)
	id, _, err := s.Create(context.Background(), alice)
	require.NoError(t, err)

	claims, err := s.AuthFunc()(request(s, http.MethodGet, id, nil))
	require.NoError(t, err)
	assert.Equal(t, alice, claims)

	_, err = s.AuthFunc()(request(s, http.MethodGet, "", nil))
	assert.ErrorIs(t, err, ErrNoSession)
	_, err = s.AuthFunc()(request(s, http.MethodGet, strings.Repeat("a", 43), nil))
	assert.ErrorIs(t, err, ErrInvalidSession)
}

func TestAuthFunc_CSRFOnCookieAuthenticatedWrites(t *testing.T) {
	s, _ := newTestSessions(t, nil)
	id, sess, err := s.Create(context.Background(), alice)
	require.NoError(t, err)
	auth := s.AuthFunc()

	for _, m := range []string{http.MethodGet, http.MethodHead, http.MethodOptions} {
		_, err := auth(request(s, m, id, nil))
		assert.NoError(t, err, "%s reads: no token needed", m)
	}
	// Every other method writes; so does a request with no method, as an
	// rpc call's synthetic one is.
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, "PROPFIND", http.MethodTrace, ""} {
		r := request(s, m, id, nil)
		r.Method = m
		_, err := auth(r)
		assert.ErrorIs(t, err, ErrCSRF, "%q without a token", m)

		r = request(s, m, id, map[string]string{CSRFHeader: "wrong"})
		r.Method = m
		_, err = auth(r)
		assert.ErrorIs(t, err, ErrCSRF, "%q with the wrong token", m)

		r = request(s, m, id, map[string]string{CSRFHeader: sess.CSRF})
		r.Method = m
		_, err = auth(r)
		assert.NoError(t, err, "%q with the session's token", m)
	}
}

func TestAuthFunc_CSRFTokenIsPerSession(t *testing.T) {
	s, _ := newTestSessions(t, nil)
	idA, _, err := s.Create(context.Background(), alice)
	require.NoError(t, err)
	_, other, err := s.Create(context.Background(), api.Claims{Subject: "mallory"})
	require.NoError(t, err)
	_, err = s.AuthFunc()(request(s, http.MethodPost, idA, map[string]string{CSRFHeader: other.CSRF}))
	assert.ErrorIs(t, err, ErrCSRF, "another session's token is no token")
}

func TestCookie_Attributes(t *testing.T) {
	for _, secure := range []bool{false, true} {
		s, _ := newTestSessions(t, func(c *SessionConfig) { c.Secure = secure })
		id, sess, err := s.Create(context.Background(), alice)
		require.NoError(t, err)
		rec := httptest.NewRecorder()
		s.SetCookie(rec, id, sess)
		cs := rec.Result().Cookies()
		require.Len(t, cs, 1)
		c := cs[0]
		assert.Equal(t, id, c.Value)
		assert.True(t, c.HttpOnly)
		assert.Equal(t, http.SameSiteLaxMode, c.SameSite)
		assert.Equal(t, "/", c.Path)
		assert.Empty(t, c.Domain, "no Domain: host-only")
		assert.Equal(t, secure, c.Secure)
		assert.InDelta(t, int(DefaultIdleTTL/time.Second), c.MaxAge, 2)
		if secure {
			assert.Equal(t, "__Host-session", c.Name)
		} else {
			assert.Equal(t, "session", c.Name)
		}
	}
}

func TestCookie_SecureServiceIgnoresThePlainCookie(t *testing.T) {
	// A plain-named cookie can be planted from a sibling domain or over
	// http; a Secure service reads only the __Host- one.
	s, _ := newTestSessions(t, func(c *SessionConfig) { c.Secure = true })
	id, _, err := s.Create(context.Background(), alice)
	require.NoError(t, err)
	r := httptest.NewRequest(http.MethodGet, "/x", nil)
	r.AddCookie(&http.Cookie{Name: "session", Value: id})
	_, err = s.AuthFunc()(r)
	assert.ErrorIs(t, err, ErrNoSession)
}

func TestClearCookie(t *testing.T) {
	s, _ := newTestSessions(t, nil)
	rec := httptest.NewRecorder()
	s.ClearCookie(rec)
	c := rec.Result().Cookies()[0]
	assert.Equal(t, "", c.Value)
	assert.Negative(t, c.MaxAge)
}
