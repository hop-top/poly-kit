package cmdsurface_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"hop.top/kit/go/transport/api"
	"hop.top/kit/go/transport/cmdsurface"
)

// recordingDataStore remembers the data each state was issued with.
type recordingDataStore struct {
	*cmdsurface.InMemoryPKCEStateStore
	mu     sync.Mutex
	issued []cmdsurface.PKCEStateData
}

func (s *recordingDataStore) IssueData(ctx context.Context, provider, verifier, binding string, d cmdsurface.PKCEStateData, ttl time.Duration) (string, error) {
	s.mu.Lock()
	s.issued = append(s.issued, d)
	s.mu.Unlock()
	return s.InMemoryPKCEStateStore.IssueData(ctx, provider, verifier, binding, d, ttl)
}

func loginTestProvider() cmdsurface.PKCEProvider {
	return cmdsurface.PKCEProvider{
		Name: "idp",
		Config: oauth2.Config{
			ClientID:    "client-1",
			Scopes:      []string{"openid"},
			RedirectURL: "https://app.example/oauth/idp/callback",
			Endpoint:    oauth2.Endpoint{AuthURL: "https://idp.example/authorize", TokenURL: "https://idp.example/token"},
		},
		Login: &cmdsurface.PKCELogin{
			ReturnTo: func(raw string) (string, error) {
				if raw == "/ok" {
					return raw, nil
				}
				return "", errors.New("not allowed")
			},
		},
	}
}

func authorize(t *testing.T, p cmdsurface.PKCEProvider, store cmdsurface.PKCEStateStore, query string) *httptest.ResponseRecorder {
	t.Helper()
	router := api.NewRouter()
	require.NoError(t, cmdsurface.MountOAuthPKCE(router, []cmdsurface.PKCEProvider{p}, store))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/oauth/idp/authorize"+query, nil))
	return rec
}

func TestInMemoryPKCEStateStore_DataRoundTrip(t *testing.T) {
	s := cmdsurface.NewInMemoryPKCEStateStore()
	ctx := context.Background()
	want := cmdsurface.PKCEStateData{Nonce: "n-1", ReturnURL: "/after"}
	state, err := s.IssueData(ctx, "idp", "v-1", "b-1", want, time.Minute)
	require.NoError(t, err)

	// A wrong binding leaves the entry for the genuine browser.
	_, _, err = s.ConsumeData(ctx, "idp", state, "other")
	assert.ErrorIs(t, err, cmdsurface.ErrBindingMismatch)

	v, got, err := s.ConsumeData(ctx, "idp", state, "b-1")
	require.NoError(t, err)
	assert.Equal(t, "v-1", v)
	assert.Equal(t, want, got)

	_, _, err = s.ConsumeData(ctx, "idp", state, "b-1")
	assert.ErrorIs(t, err, cmdsurface.ErrUnknownState, "single use")
}

func TestMountOAuthPKCE_LoginNeedsDataStore(t *testing.T) {
	// Only the PKCEStateStore methods are visible through this type.
	plain := struct{ cmdsurface.PKCEStateStore }{cmdsurface.NewInMemoryPKCEStateStore()}
	err := cmdsurface.MountOAuthPKCE(api.NewRouter(), []cmdsurface.PKCEProvider{loginTestProvider()}, plain)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "PKCEDataStore")
}

func TestMountOAuthPKCE_LoginNeedsEndpoint(t *testing.T) {
	p := loginTestProvider()
	p.Config.Endpoint = oauth2.Endpoint{}
	err := cmdsurface.MountOAuthPKCE(api.NewRouter(), []cmdsurface.PKCEProvider{p}, cmdsurface.NewInMemoryPKCEStateStore())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Endpoint")
}

func TestPKCELoginAuthorize_NonceAndReturnURL(t *testing.T) {
	store := &recordingDataStore{InMemoryPKCEStateStore: cmdsurface.NewInMemoryPKCEStateStore()}
	rec := authorize(t, loginTestProvider(), store, "?return_to=/ok")
	require.Equal(t, http.StatusFound, rec.Code)

	loc, err := url.Parse(rec.Header().Get("Location"))
	require.NoError(t, err)
	q := loc.Query()
	nonce := q.Get("nonce")
	assert.GreaterOrEqual(t, len(nonce), 32, "nonce carries at least 192 bits")
	assert.Equal(t, "S256", q.Get("code_challenge_method"))
	assert.NotEmpty(t, q.Get("state"))
	assert.Equal(t, "code", q.Get("response_type"))

	require.Len(t, store.issued, 1)
	assert.Equal(t, nonce, store.issued[0].Nonce, "the nonce sent is the nonce kept for the callback")
	assert.Equal(t, "/ok", store.issued[0].ReturnURL)
	assert.NotEmpty(t, rec.Result().Cookies(), "state is bound to the browser")

	// Each sign-in has its own nonce.
	rec2 := authorize(t, loginTestProvider(), store, "")
	loc2, err := url.Parse(rec2.Header().Get("Location"))
	require.NoError(t, err)
	assert.NotEqual(t, nonce, loc2.Query().Get("nonce"))
	assert.Empty(t, store.issued[1].ReturnURL)
}

func TestPKCELoginAuthorize_RefusedReturnURLIssuesNoState(t *testing.T) {
	store := &recordingDataStore{InMemoryPKCEStateStore: cmdsurface.NewInMemoryPKCEStateStore()}
	rec := authorize(t, loginTestProvider(), store, "?return_to="+url.QueryEscape("https://evil.example/"))
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "invalid_return_to")
	assert.Empty(t, store.issued)
	assert.Empty(t, rec.Result().Cookies())
}

func TestPKCELoginAuthorize_ResolvesEndpointPerRequest(t *testing.T) {
	p := loginTestProvider()
	p.Config.Endpoint = oauth2.Endpoint{}
	p.Login.Endpoint = func(context.Context) (oauth2.Endpoint, error) {
		return oauth2.Endpoint{AuthURL: "https://disco.example/authorize", TokenURL: "https://disco.example/token"}, nil
	}
	rec := authorize(t, p, cmdsurface.NewInMemoryPKCEStateStore(), "")
	require.Equal(t, http.StatusFound, rec.Code)
	assert.Contains(t, rec.Header().Get("Location"), "https://disco.example/authorize?")

	p.Login.Endpoint = func(context.Context) (oauth2.Endpoint, error) { return oauth2.Endpoint{}, errors.New("down") }
	rec = authorize(t, p, cmdsurface.NewInMemoryPKCEStateStore(), "")
	assert.Equal(t, http.StatusBadGateway, rec.Code)
	assert.Contains(t, rec.Body.String(), "discovery_failed")
}
