package login

import (
	"context"
	"time"

	"hop.top/kit/go/storage/kv"
)

const sessionKeyPrefix = "login/session/"

// KVSessionStore is the [SessionStore] over a kv store: sessions survive a
// restart and, over a file every process opens (sqlite), are shared by the
// api, mcp and rpc services. scs hands it hashed tokens.
type KVSessionStore struct{ kv kv.TTLStore }

// NewKVSessionStore returns a [SessionStore] over s. Share s with
// [NewKVStateStore]: their keys do not collide.
func NewKVSessionStore(s kv.TTLStore) *KVSessionStore { return &KVSessionStore{kv: s} }

// FindCtx implements scs.CtxStore. An absent or expired record is not
// found, not an error.
func (k *KVSessionStore) FindCtx(ctx context.Context, token string) ([]byte, bool, error) {
	return k.kv.Get(ctx, sessionKeyPrefix+token)
}

// CommitCtx implements scs.CtxStore. A record already expired is stored as
// nothing live, as kv does.
func (k *KVSessionStore) CommitCtx(ctx context.Context, token string, b []byte, expiry time.Time) error {
	return k.kv.PutWithTTL(ctx, sessionKeyPrefix+token, b, time.Until(expiry))
}

// DeleteCtx implements scs.CtxStore.
func (k *KVSessionStore) DeleteCtx(ctx context.Context, token string) error {
	return k.kv.Delete(ctx, sessionKeyPrefix+token)
}

// Find implements scs.Store.
func (k *KVSessionStore) Find(token string) ([]byte, bool, error) {
	return k.FindCtx(context.Background(), token)
}

// Commit implements scs.Store.
func (k *KVSessionStore) Commit(token string, b []byte, expiry time.Time) error {
	return k.CommitCtx(context.Background(), token, b, expiry)
}

// Delete implements scs.Store.
func (k *KVSessionStore) Delete(token string) error {
	return k.DeleteCtx(context.Background(), token)
}
