package login

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"hop.top/kit/go/storage/kv"
	"hop.top/kit/go/transport/cmdsurface"
)

const (
	stateKeyPrefix = "login/state/"
	usedKeyPrefix  = "login/state-used/"
	// DefaultStateTTL is how long a sign-in may take when the caller gives
	// no positive ttl: the kv store has no "never expires" an unauthenticated
	// route should be allowed to fill.
	DefaultStateTTL = 10 * time.Minute
)

// KVStateStore is a [cmdsurface.PKCEDataStore] over a kv store, so a sign-in
// started before a restart finishes after it, and the process that serves
// the callback need not be the one that served authorize. Records are keyed
// by the hash of the state.
//
// A state is single use across every process that shares the store: Consume
// claims it with kv's atomic insert-if-absent, so two callbacks racing on one
// state cannot both win.
type KVStateStore struct{ kv kv.TTLInserter }

// NewKVStateStore returns a state store over s. Share s with
// [NewKVSessionStore]: their keys do not collide. The sqlite and badger kv
// backends qualify.
func NewKVStateStore(s kv.TTLInserter) *KVStateStore { return &KVStateStore{kv: s} }

type stateRecord struct {
	Provider string                   `json:"p"`
	Verifier string                   `json:"v"`
	Binding  string                   `json:"b,omitempty"`
	Data     cmdsurface.PKCEStateData `json:"d"`
	Expires  time.Time                `json:"e"`
}

// Issue implements [cmdsurface.PKCEStateStore].
func (k *KVStateStore) Issue(ctx context.Context, provider, verifier, binding string, ttl time.Duration) (string, error) {
	return k.IssueData(ctx, provider, verifier, binding, cmdsurface.PKCEStateData{}, ttl)
}

// IssueData implements [cmdsurface.PKCEDataStore].
func (k *KVStateStore) IssueData(
	ctx context.Context, provider, verifier, binding string, data cmdsurface.PKCEStateData, ttl time.Duration,
) (string, error) {
	if provider == "" {
		return "", errors.New("login: empty oauth provider name")
	}
	if verifier == "" {
		return "", errors.New("login: empty pkce verifier")
	}
	if ttl <= 0 {
		ttl = DefaultStateTTL
	}
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	state := base64.RawURLEncoding.EncodeToString(b[:])
	raw, err := json.Marshal(stateRecord{
		Provider: provider, Verifier: verifier, Binding: binding, Data: data, Expires: time.Now().Add(ttl),
	})
	if err != nil {
		return "", err
	}
	if err := k.kv.PutWithTTL(ctx, storeKey(stateKeyPrefix, state), raw, ttl); err != nil {
		return "", fmt.Errorf("login: store state: %w", err)
	}
	return state, nil
}

// Consume implements [cmdsurface.PKCEStateStore].
func (k *KVStateStore) Consume(ctx context.Context, provider, state, binding string) (string, error) {
	v, _, err := k.ConsumeData(ctx, provider, state, binding)
	return v, err
}

// ConsumeData implements [cmdsurface.PKCEDataStore]. A binding that does not
// match leaves the state for the browser that holds the right one.
func (k *KVStateStore) ConsumeData(
	ctx context.Context, provider, state, binding string,
) (string, cmdsurface.PKCEStateData, error) {
	none := cmdsurface.PKCEStateData{}
	if state == "" {
		return "", none, cmdsurface.ErrUnknownState
	}
	key := storeKey(stateKeyPrefix, state)
	raw, ok, err := k.kv.Get(ctx, key)
	if err != nil {
		return "", none, fmt.Errorf("login: read state: %w", err)
	}
	if !ok {
		return "", none, cmdsurface.ErrUnknownState
	}
	var rec stateRecord
	if json.Unmarshal(raw, &rec) != nil || !time.Now().Before(rec.Expires) {
		_ = k.kv.Delete(ctx, key)
		return "", none, cmdsurface.ErrUnknownState
	}
	if subtle.ConstantTimeCompare([]byte(rec.Provider), []byte(provider)) != 1 {
		_ = k.kv.Delete(ctx, key)
		return "", none, cmdsurface.ErrUnknownState
	}
	if rec.Binding != "" && subtle.ConstantTimeCompare([]byte(rec.Binding), []byte(binding)) != 1 {
		return "", none, cmdsurface.ErrBindingMismatch
	}
	// The claim: whoever inserts the marker owns the state. The marker
	// outlives the record, so a late racer finds it too.
	won, err := k.kv.PutIfAbsentWithTTL(ctx, storeKey(usedKeyPrefix, state), []byte{1}, time.Until(rec.Expires)+time.Minute)
	if err != nil {
		return "", none, fmt.Errorf("login: claim state: %w", err)
	}
	if !won {
		return "", none, cmdsurface.ErrUnknownState
	}
	_ = k.kv.Delete(ctx, key)
	return rec.Verifier, rec.Data, nil
}

var _ cmdsurface.PKCEDataStore = (*KVStateStore)(nil)

// storeKey is the key a record lives under: the hash of its id, so a copy
// of the store file holds no state or cookie anyone could present.
func storeKey(prefix, id string) string {
	sum := sha256.Sum256([]byte(id))
	return prefix + hex.EncodeToString(sum[:])
}
