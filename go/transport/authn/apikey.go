package authn

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"sort"
	"strings"
	"time"

	"hop.top/kit/go/storage/kv"
	"hop.top/kit/go/transport/api"
)

// API keys are opaque bearer credentials kit issues and checks itself:
// "kit_<id>_<secret>", where id is 8 random bytes and secret 32, both
// hex. The store keeps, per id, the principal, tenant, scopes, expiry,
// revocation and a hash of the secret — never the secret.
//
// The hash is SHA-256 over a domain-separated encoding of the id and
// the secret, compared in constant time. A slow password KDF (argon2id,
// bcrypt) exists to make guessing a low-entropy secret expensive; a
// 256-bit random secret cannot be guessed at any speed, so a KDF would
// only add latency to every request and a CPU cost an unauthenticated
// caller could impose. The id in the domain separation keeps a hash
// from matching under any other id.
const (
	// APIKeyPrefix begins every API key, so secret scanners and people
	// recognize one.
	APIKeyPrefix = "kit"
	// APIKeyHeader is the header an API key may ride in instead of
	// Authorization: Bearer.
	APIKeyHeader = "X-API-Key"
	// apiKeyStorePrefix namespaces the records in the kv store.
	apiKeyStorePrefix = "apikey/"
	// apiKeyLastUsedPrefix holds last-use stamps apart from the
	// records (and outside the "apikey/" scan List makes).
	apiKeyLastUsedPrefix = "apikey-last/"
	apiKeyHashDomain     = "kit-apikey-v1"
	apiKeyIDBytes        = 8
	apiKeySecretBytes    = 32
)

// ErrAPIKeyNotFound is a revoke or lookup of an id the store lacks.
var ErrAPIKeyNotFound = errors.New("authn: no such api key")

// APIKey is one stored key: everything but the secret.
type APIKey struct {
	// ID is the key's public identifier, the middle part of the key.
	ID string `json:"id"`
	// Principal, Tenant and Scopes are the caller the key stands for.
	Principal string   `json:"principal"`
	Tenant    string   `json:"tenant,omitempty"`
	Scopes    []string `json:"scopes,omitempty"`
	// CreatedAt is when the key was issued.
	CreatedAt time.Time `json:"created_at"`
	// ExpiresAt, when set, is when the key stops working.
	ExpiresAt time.Time `json:"expires_at,omitzero"`
	// RevokedAt, when set, is when the key was revoked.
	RevokedAt time.Time `json:"revoked_at,omitzero"`
	// Name is a human label for the key.
	Name string `json:"name,omitempty"`
	// Labels is free-form key/value metadata.
	Labels map[string]string `json:"labels,omitempty"`
	// LastUsedAt, when set, is the last successful verification; it is
	// recorded only when [APIKeys.WithLastUsed] is on.
	LastUsedAt time.Time `json:"last_used_at,omitzero"`
	// Hash is the hex SHA-256 of the domain-separated id and secret.
	Hash string `json:"hash"`
}

// Claims returns the claims value an [api.AuthFunc] hands the
// transports.
func (k *APIKey) Claims() api.Claims {
	return api.Claims{Subject: k.Principal, Tenant: k.Tenant, Scopes: k.Scopes, Method: MethodAPIKey}
}

// NewAPIKey is what [APIKeys.Create] issues a key for.
type NewAPIKey struct {
	Principal string
	Tenant    string
	Scopes    []string
	// TTL, when positive, sets the key's expiry; zero never expires.
	TTL time.Duration
	// Name is a human label for the key.
	Name string
	// Labels is free-form key/value metadata; it is copied.
	Labels map[string]string
}

// APIKeys issues, lists, revokes and verifies API keys held in a kv
// store. The store is shared with whatever else opened it: `token key
// create` in one process, the serving process in another.
type APIKeys struct {
	store         kv.Store
	now           func() time.Time
	check         func(ctx context.Context, t *Token) error
	prefix        string
	domain        string
	trackLastUsed bool
}

// NewAPIKeys returns API keys over store. now is the clock; nil means
// time.Now.
func NewAPIKeys(store kv.Store, now func() time.Time) *APIKeys {
	if now == nil {
		now = time.Now
	}
	return &APIKeys{store: store, now: now, prefix: APIKeyPrefix, domain: apiKeyHashDomain}
}

// WithPrefix returns the keys issuing and accepting prefix in place
// of [APIKeyPrefix] ("acme" for "acme_<id>_<secret>"). It must be one
// non-empty word without "_" or a space.
func (k *APIKeys) WithPrefix(prefix string) (*APIKeys, error) {
	if prefix == "" || strings.ContainsAny(prefix, "_ ") {
		return nil, fmt.Errorf("authn: api key prefix %q: one non-empty word without '_'", prefix)
	}
	cp := *k
	cp.prefix = prefix
	return &cp, nil
}

// WithHashDomain returns the keys hashing secrets under domain in
// place of the default, so hashes an existing deployment stored keep
// verifying when it moves onto these keys.
func (k *APIKeys) WithHashDomain(domain string) *APIKeys {
	cp := *k
	cp.domain = domain
	return &cp
}

// WithLastUsed returns the keys recording [APIKey.LastUsedAt] on each
// successful verification. Off by default: it turns every read into a
// write, and the read-modify-write is not atomic against a concurrent
// revoke from another process (the key is re-read first and left alone
// when revoked, narrowing but not closing the window).
func (k *APIKeys) WithLastUsed(on bool) *APIKeys {
	cp := *k
	cp.trackLastUsed = on
	return &cp
}

// WithCheck returns the keys with check run on every key that passed
// verification, as [Options.Check] runs on a verified token: the key
// is presented as its [APIKey.Token], and a non-nil error refuses it,
// wrapping [ErrInvalidToken]. It is the revocation hook a deny list
// shared with the token verifiers plugs into; `token key revoke`
// remains the way to revoke one key.
func (k *APIKeys) WithCheck(check func(ctx context.Context, t *Token) error) *APIKeys {
	cp := *k
	cp.check = check
	return &cp
}

// Token presents the key as a verified token: its principal, tenant
// and scopes, its id as jti, issued at its creation, expiring when it
// does (zero when it never does).
func (k *APIKey) Token() *Token {
	return &Token{
		Subject:  k.Principal,
		Tenant:   k.Tenant,
		Scopes:   k.Scopes,
		ID:       k.ID,
		IssuedAt: k.CreatedAt,
		Expiry:   k.ExpiresAt,
	}
}

// Create issues a key and returns it with its record. The key is
// shown once: only its hash is stored.
func (k *APIKeys) Create(ctx context.Context, spec NewAPIKey) (string, *APIKey, error) {
	if strings.TrimSpace(spec.Principal) == "" {
		return "", nil, errors.New("authn: an api key needs a principal")
	}
	for _, s := range spec.Scopes {
		if s == "" || strings.ContainsAny(s, " \t\r\n") {
			return "", nil, fmt.Errorf("authn: scope %q: a scope is one non-empty word with no spaces", s)
		}
	}
	idb := make([]byte, apiKeyIDBytes)
	secret := make([]byte, apiKeySecretBytes)
	if _, err := rand.Read(idb); err != nil {
		return "", nil, err
	}
	if _, err := rand.Read(secret); err != nil {
		return "", nil, err
	}
	id, sec := hex.EncodeToString(idb), hex.EncodeToString(secret)
	now := k.now().UTC()
	rec := &APIKey{
		ID:        id,
		Principal: spec.Principal,
		Tenant:    spec.Tenant,
		Scopes:    spec.Scopes,
		CreatedAt: now,
		Hash:      k.hash(id, sec),
		Name:      spec.Name,
		Labels:    maps.Clone(spec.Labels),
	}
	if spec.TTL > 0 {
		rec.ExpiresAt = now.Add(spec.TTL)
	}
	if err := k.put(ctx, rec); err != nil {
		return "", nil, err
	}
	return k.prefix + "_" + id + "_" + sec, rec, nil
}

// Get returns the stored key with id, wrapping [ErrAPIKeyNotFound]
// when the store lacks it.
func (k *APIKeys) Get(ctx context.Context, id string) (*APIKey, error) {
	rec, err := k.get(ctx, id)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return nil, fmt.Errorf("%w: %s", ErrAPIKeyNotFound, id)
	}
	return rec, nil
}

// List returns every stored key, newest first.
func (k *APIKeys) List(ctx context.Context) ([]APIKey, error) {
	ids, err := k.store.List(ctx, apiKeyStorePrefix)
	if err != nil {
		return nil, err
	}
	out := make([]APIKey, 0, len(ids))
	for _, key := range ids {
		rec, err := k.get(ctx, strings.TrimPrefix(key, apiKeyStorePrefix))
		if err != nil {
			return nil, err
		}
		if rec != nil {
			out = append(out, *rec)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// Revoke marks the key with id revoked; it stops working at once. The
// record stays, so the audit trail still names whose key it was.
// Revoking a revoked key is not an error.
func (k *APIKeys) Revoke(ctx context.Context, id string) (*APIKey, error) {
	rec, err := k.getRaw(ctx, id)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return nil, fmt.Errorf("%w: %s", ErrAPIKeyNotFound, id)
	}
	if rec.RevokedAt.IsZero() {
		rec.RevokedAt = k.now().UTC()
		if err := k.put(ctx, rec); err != nil {
			return nil, err
		}
	}
	return rec, nil
}

// Verify checks raw, a full API key, and returns its record. Refusals
// wrap [ErrInvalidToken]: a malformed key, an unknown id, a secret that
// does not match, a revoked or expired key, one the [APIKeys.WithCheck]
// check refuses.
func (k *APIKeys) Verify(ctx context.Context, raw string) (*APIKey, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ErrNoToken
	}
	parts := strings.Split(raw, "_")
	if len(parts) != 3 || parts[0] != k.prefix || !isHex(parts[1], apiKeyIDBytes) ||
		!isHex(parts[2], apiKeySecretBytes) {
		return nil, invalid("not a %s api key", k.prefix)
	}
	id, sec := parts[1], parts[2]
	rec, err := k.get(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrKeySetUnavailable, err)
	}
	want := []byte(k.hash(id, sec))
	if rec == nil {
		// Spend the comparison anyway, so an unknown id and a wrong
		// secret take the same time.
		subtle.ConstantTimeCompare(want, want)
		return nil, invalid("unknown api key")
	}
	if subtle.ConstantTimeCompare(want, []byte(rec.Hash)) != 1 {
		return nil, invalid("unknown api key")
	}
	now := k.now()
	if !rec.RevokedAt.IsZero() {
		return nil, invalid("api key %s was revoked", id)
	}
	if !rec.ExpiresAt.IsZero() && !now.Before(rec.ExpiresAt) {
		return nil, invalid("api key %s expired", id)
	}
	if k.check != nil {
		if err := k.check(ctx, rec.Token()); err != nil {
			return nil, invalid("%v", err)
		}
	}
	if k.trackLastUsed {
		// The stamp is its own kv entry: rewriting the record here
		// (get, mutate, put) would overwrite a revoke landing between
		// the two.
		at := now.UTC()
		if err := k.store.Put(ctx, apiKeyLastUsedPrefix+id, []byte(at.Format(time.RFC3339Nano))); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrKeySetUnavailable, err)
		}
		rec.LastUsedAt = at
	}
	return rec, nil
}

// AuthFunc returns the keys as an [api.AuthFunc]: the key is read from
// the X-API-Key header, else from Authorization: Bearer, and the
// caller is its principal, tenant and scopes.
func (k *APIKeys) AuthFunc() api.AuthFunc {
	return func(r *http.Request) (any, error) {
		raw := strings.TrimSpace(r.Header.Get(APIKeyHeader))
		if raw == "" {
			var err error
			if raw, err = BearerToken(r); err != nil {
				return nil, fmt.Errorf("%w: send it as %s or Authorization: Bearer", err, APIKeyHeader)
			}
		}
		rec, err := k.Verify(r.Context(), raw)
		if err != nil {
			return nil, err
		}
		return rec.Claims(), nil
	}
}

// get is the record with its last-used stamp merged in.
func (k *APIKeys) get(ctx context.Context, id string) (*APIKey, error) {
	rec, err := k.getRaw(ctx, id)
	if err != nil || rec == nil {
		return rec, err
	}
	data, ok, err := k.store.Get(ctx, apiKeyLastUsedPrefix+id)
	if err != nil {
		return nil, err
	}
	if ok {
		if t, perr := time.Parse(time.RFC3339Nano, string(data)); perr == nil && t.After(rec.LastUsedAt) {
			rec.LastUsedAt = t
		}
	}
	return rec, nil
}

// getRaw is the stored record alone; a write-back starts from it so
// the merged stamp is not copied into the authorization record.
func (k *APIKeys) getRaw(ctx context.Context, id string) (*APIKey, error) {
	data, ok, err := k.store.Get(ctx, apiKeyStorePrefix+id)
	if err != nil || !ok {
		return nil, err
	}
	var rec APIKey
	if err := json.Unmarshal(data, &rec); err != nil {
		return nil, fmt.Errorf("authn: api key %s: %w", id, err)
	}
	return &rec, nil
}

func (k *APIKeys) put(ctx context.Context, rec *APIKey) error {
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	return k.store.Put(ctx, apiKeyStorePrefix+rec.ID, data)
}

// hash is the stored hash of a key's secret.
func (k *APIKeys) hash(id, secret string) string {
	h := sha256.New()
	h.Write([]byte(k.domain))
	h.Write([]byte{0})
	h.Write([]byte(id))
	h.Write([]byte{0})
	h.Write([]byte(secret))
	return hex.EncodeToString(h.Sum(nil))
}

// isHex reports whether s is n bytes of lowercase hex.
func isHex(s string, n int) bool {
	if len(s) != 2*n {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
