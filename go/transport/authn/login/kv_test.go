package login_test

import (
	"context"
	"net/http"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/storage/kv"
	"hop.top/kit/go/storage/kv/memory"
	_ "hop.top/kit/go/storage/kv/sqlite"
	"hop.top/kit/go/transport/api"
	"hop.top/kit/go/transport/authn/login"
	"hop.top/kit/go/transport/cmdsurface"
)

func TestKVSessionStore_RoundTripAndHashedKeys(t *testing.T) {
	ctx := context.Background()
	backing := memory.New()
	s, err := login.NewSessions(login.SessionConfig{Store: login.NewKVSessionStore(backing)})
	require.NoError(t, err)
	id, sess, err := s.Create(ctx, api.Claims{Subject: "alice", Tenant: "acme", Method: "session"})
	require.NoError(t, err)

	got, err := s.Lookup(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, sess.Claims, got.Claims)
	assert.Equal(t, sess.CSRF, got.CSRF)

	keys, err := backing.List(ctx, "")
	require.NoError(t, err)
	require.Len(t, keys, 1)
	assert.NotContains(t, keys[0], id, "the store holds the hash of the cookie, not the cookie")

	require.NoError(t, s.Delete(ctx, id))
	_, err = s.Lookup(ctx, id)
	assert.ErrorIs(t, err, login.ErrInvalidSession)
	keys, _ = backing.List(ctx, "")
	assert.Empty(t, keys)
}

func TestKVSessionStore_RecordsExpireInTheStore(t *testing.T) {
	ctx := context.Background()
	backing := memory.New()
	st := login.NewKVSessionStore(backing)
	s, err := login.NewSessions(login.SessionConfig{Store: st, IdleTTL: 80 * time.Millisecond, AbsoluteTTL: time.Hour})
	require.NoError(t, err)
	_, _, err = s.Create(ctx, api.Claims{Subject: "alice"})
	require.NoError(t, err)
	time.Sleep(160 * time.Millisecond)
	keys, _ := backing.List(ctx, "")
	assert.Empty(t, keys, "the kv TTL drops the record")
}

func TestKVSessionStore_UnreadableRecordIsNoSession(t *testing.T) {
	ctx := context.Background()
	backing := memory.New()
	s, err := login.NewSessions(login.SessionConfig{Store: login.NewKVSessionStore(backing)})
	require.NoError(t, err)
	id, _, err := s.Create(ctx, api.Claims{Subject: "alice"})
	require.NoError(t, err)
	keys, _ := backing.List(ctx, "")
	require.NoError(t, backing.Put(ctx, keys[0], []byte("not a gob")))
	_, err = s.Lookup(ctx, id)
	assert.Error(t, err, "a record that does not decode is no session")
}

func TestSessions_OverKV_SharedAcrossProcesses(t *testing.T) {
	// Two stores over one sqlite file are two processes: a session one
	// issues, the other (an mcp or rpc service) accepts, and a logout in
	// either ends it in both.
	path := filepath.Join(t.TempDir(), "sessions.db")
	open := func() kv.Store {
		s, err := kv.Open(kv.Config{Backend: "sqlite", Path: path})
		require.NoError(t, err)
		t.Cleanup(func() { _ = s.Close() })
		return s
	}
	mk := func(s kv.Store) *login.Sessions {
		out, err := login.NewSessions(login.SessionConfig{Store: login.NewKVSessionStore(s.(kv.TTLStore))})
		require.NoError(t, err)
		return out
	}
	api1, mcp := mk(open()), mk(open())
	ctx := context.Background()
	id, _, err := api1.Create(ctx, api.Claims{Subject: "alice"})
	require.NoError(t, err)

	got, err := mcp.Lookup(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "alice", got.Claims.Subject)

	require.NoError(t, mcp.Delete(ctx, id))
	_, err = api1.Lookup(ctx, id)
	assert.ErrorIs(t, err, login.ErrInvalidSession)
}

func newKVStates(t *testing.T) *login.KVStateStore {
	t.Helper()
	return login.NewKVStateStore(memory.New())
}

func TestKVStateStore_RoundTrip(t *testing.T) {
	ctx := context.Background()
	s := newKVStates(t)
	want := cmdsurface.PKCEStateData{Nonce: "n", ReturnURL: "/r"}
	state, err := s.IssueData(ctx, "login", "verifier-1", "bind-1", want, time.Minute)
	require.NoError(t, err)

	_, _, err = s.ConsumeData(ctx, "login", state, "bind-other")
	assert.ErrorIs(t, err, cmdsurface.ErrBindingMismatch)

	v, got, err := s.ConsumeData(ctx, "login", state, "bind-1")
	require.NoError(t, err)
	assert.Equal(t, "verifier-1", v)
	assert.Equal(t, want, got)

	_, _, err = s.ConsumeData(ctx, "login", state, "bind-1")
	assert.ErrorIs(t, err, cmdsurface.ErrUnknownState, "single use")
}

func TestKVStateStore_Refusals(t *testing.T) {
	ctx := context.Background()
	s := newKVStates(t)
	_, _, err := s.ConsumeData(ctx, "login", "", "")
	assert.ErrorIs(t, err, cmdsurface.ErrUnknownState)
	_, _, err = s.ConsumeData(ctx, "login", "never-issued", "")
	assert.ErrorIs(t, err, cmdsurface.ErrUnknownState)

	state, err := s.Issue(ctx, "login", "v", "b", time.Minute)
	require.NoError(t, err)
	_, err = s.Consume(ctx, "other-provider", state, "b")
	assert.ErrorIs(t, err, cmdsurface.ErrUnknownState, "state of another provider")
	_, err = s.Consume(ctx, "login", state, "b")
	assert.ErrorIs(t, err, cmdsurface.ErrUnknownState, "and it was burned doing so")

	_, err = s.Issue(ctx, "", "v", "", time.Minute)
	assert.Error(t, err)
	_, err = s.Issue(ctx, "login", "", "", time.Minute)
	assert.Error(t, err)
}

func TestKVStateStore_Expiry(t *testing.T) {
	ctx := context.Background()
	s := newKVStates(t)
	state, err := s.Issue(ctx, "login", "v", "b", 30*time.Millisecond)
	require.NoError(t, err)
	time.Sleep(60 * time.Millisecond)
	_, err = s.Consume(ctx, "login", state, "b")
	assert.ErrorIs(t, err, cmdsurface.ErrUnknownState)
}

func TestKVStateStore_ConcurrentConsumeHasOneWinner(t *testing.T) {
	// Several processes over one file: only one callback may use a state.
	path := filepath.Join(t.TempDir(), "state.db")
	var stores []*login.KVStateStore
	for range 4 {
		s, err := kv.Open(kv.Config{Backend: "sqlite", Path: path})
		require.NoError(t, err)
		t.Cleanup(func() { _ = s.Close() })
		stores = append(stores, login.NewKVStateStore(s.(kv.TTLInserter)))
	}
	ctx := context.Background()
	state, err := stores[0].Issue(ctx, "login", "v", "b", time.Minute)
	require.NoError(t, err)

	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := stores[i%len(stores)].Consume(ctx, "login", state, "b"); err == nil {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	assert.Equal(t, int32(1), wins.Load())
}

func TestKVStateStore_DrivesASignIn(t *testing.T) {
	a := newAppStates(t, login.NewKVStateStore(memory.New()), nil)
	status, _ := signIn(t, a, "?return_to=/after")
	assert.Equal(t, http.StatusNotFound, status, "the browser ends up on the return URL")
	ids := a.signedIn()
	require.Len(t, ids, 1)
	assert.Equal(t, "/after", ids[0].ReturnURL, "the return URL survived the kv round trip")
}
