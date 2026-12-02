package service

import (
	"context"
	"fmt"
	"net/http"
	"sync"

	"hop.top/kit/go/console/cli"
	"hop.top/kit/go/storage/kv"
	"hop.top/kit/go/transport/api"
	"hop.top/kit/go/transport/authn"
)

// AuthModeAPIKey is the services.<svc>.auth.mode value that makes a
// kit-issued API key the credential: X-API-Key, or Authorization:
// Bearer, checked against the store auth.apikey names.
const AuthModeAPIKey = "apikey"

const authAPIKeyBlock = "auth.apikey"

// DefaultAPIKeyBackend is the kv backend API keys live in unless
// auth.apikey.backend or APIKeysConfig names another. Its driver must
// be imported: hop.top/kit/go/storage/kv/sqlite.
const DefaultAPIKeyBackend = "sqlite"

// APIKeysConfig is the code default for the API key store, which
// services.<svc>.auth.apikey overrides key by key.
type APIKeysConfig struct {
	// Backend is the kv backend; empty means [DefaultAPIKeyBackend].
	// Its driver must be imported.
	Backend string
	// Path is the store's file (sqlite) or directory (badger); empty
	// means <data dir>/<tool>/apikeys.db.
	Path string
}

// WithAPIKeys gives the tool kit-issued API keys: it mounts
// `token key create|list|revoke` on the token command, with or without
// WithAPI, and sets the store's code default. A service serves them
// under auth.mode: apikey, so a tool serving only mcp or rpc issues
// its own keys.
// The store's kv driver must be imported by the tool, sqlite by default:
//
//	import _ "hop.top/kit/go/storage/kv/sqlite"
func WithAPIKeys(cfg APIKeysConfig) func(*cli.Root) {
	return func(r *cli.Root) { stateOf(r).apiKeysCfg = &cfg }
}

// apiKeyStoreConfig resolves the kv store svc's API keys live in:
// services.<svc>.auth.apikey, then services.all, then the code
// default, then the kit default. It opens nothing.
func (t tlsResolver) apiKeyStoreConfig(r *cli.Root) (kv.Config, error) {
	spec := fileStoreSpec{block: authAPIKeyBlock, file: "apikeys.db", what: "API keys"}
	if st, ok := lookup(r); ok && st.apiKeysCfg != nil {
		spec.codeBackend, spec.codePath = st.apiKeysCfg.Backend, st.apiKeysCfg.Path
	}
	return t.fileStoreConfig(r, spec)
}

// openAPIKeyStore opens the store cfg names, owner-only; see
// [openFileStore].
func openAPIKeyStore(ctx context.Context, cfg kv.Config) (kv.Store, error) {
	return openFileStore(ctx, cfg)
}

// apiKeyVerifier verifies API keys against a store it opens on the
// first request and keeps open until Close. A request after Close —
// one still draining as the service stops — opens the store for
// itself, so it is judged, not refused.
type apiKeyVerifier struct {
	cfg kv.Config
	// check is the WithTokenCheck revocation hook, nil when unset.
	check  func(context.Context, *authn.Token) error
	mu     sync.RWMutex
	store  kv.Store
	closed bool
}

func (v *apiKeyVerifier) AuthFunc() api.AuthFunc {
	return func(r *http.Request) (any, error) {
		keys, done, err := v.acquire(r.Context())
		if err != nil {
			return nil, fmt.Errorf("%w: %v", authn.ErrKeySetUnavailable, err)
		}
		defer done()
		return keys.AuthFunc()(r)
	}
}

// acquire returns API keys over the shared store, held open until done
// is called, or over a store of the call's own once v is closed.
func (v *apiKeyVerifier) acquire(ctx context.Context) (*authn.APIKeys, func(), error) {
	for {
		v.mu.RLock()
		if v.store != nil {
			return authn.NewAPIKeys(v.store, nil).WithCheck(v.check), v.mu.RUnlock, nil
		}
		v.mu.RUnlock()

		v.mu.Lock()
		if v.closed {
			v.mu.Unlock()
			s, err := openAPIKeyStore(context.WithoutCancel(ctx), v.cfg)
			if err != nil {
				return nil, nil, err
			}
			return authn.NewAPIKeys(s, nil).WithCheck(v.check), func() { _ = s.Close() }, nil
		}
		if v.store == nil {
			s, err := openAPIKeyStore(context.WithoutCancel(ctx), v.cfg)
			if err != nil {
				v.mu.Unlock()
				return nil, nil, err
			}
			v.store = s
		}
		v.mu.Unlock()
	}
}

// Close closes the shared store once no request holds it.
func (v *apiKeyVerifier) Close() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.closed = true
	if v.store == nil {
		return nil
	}
	err := v.store.Close()
	v.store = nil
	return err
}
