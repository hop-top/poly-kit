package api_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"hop.top/kit/go/transport/api"
)

// TestAuthExtraOf pins the Meta.Extra entries a verified credential
// contributes: one auth.* key per non-empty claim, act as compact JSON,
// read from a Claims or a decoded JWT payload.
func TestAuthExtraOf(t *testing.T) {
	full := api.Claims{
		Subject: "alice", Tenant: "acme", Scopes: []string{"read"},
		Method: "oidc", Issuer: "https://idp.test", ID: "j-1", KeyID: "k-1",
		AuthorizedParty: "web", Actor: `{"sub":"agent-7"}`,
	}
	want := map[string]string{
		api.ExtraAuthMethod:          "oidc",
		api.ExtraAuthIssuer:          "https://idp.test",
		api.ExtraAuthTokenID:         "j-1",
		api.ExtraAuthKeyID:           "k-1",
		api.ExtraAuthAuthorizedParty: "web",
		api.ExtraAuthActor:           `{"sub":"agent-7"}`,
	}
	for _, c := range []struct {
		name   string
		claims any
		want   map[string]string
	}{
		{"claims", full, want},
		{"pointer", &full, want},
		{"empty fields omitted", api.Claims{Subject: "alice", Method: "apikey"},
			map[string]string{api.ExtraAuthMethod: "apikey"}},
		{"jwt payload", map[string]any{
			"sub": "alice", "iss": "https://idp.test", "jti": "j-1", "azp": "web",
			"act": map[string]any{"sub": "agent-7", "act": map[string]any{"sub": "svc"}},
		}, map[string]string{
			api.ExtraAuthIssuer:          "https://idp.test",
			api.ExtraAuthTokenID:         "j-1",
			api.ExtraAuthAuthorizedParty: "web",
			api.ExtraAuthActor:           `{"act":{"sub":"svc"},"sub":"agent-7"}`,
		}},
		{"nothing to add", api.Claims{Subject: "alice"}, nil},
		{"nil pointer", (*api.Claims)(nil), nil},
		{"unknown shape", adopterClaims{user: "alice"}, nil},
		{"nil", nil, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, api.AuthExtraOf(c.claims))
		})
	}
}

// TestIsAuthExtraKey pins the reserved prefix: what a transport drops
// from a client's Extra so no caller can claim how it was verified.
func TestIsAuthExtraKey(t *testing.T) {
	for k, want := range map[string]bool{
		api.ExtraAuthMethod: true, "auth.anything": true,
		"auth": false, "authority": false, "scopes": false, "": false,
	} {
		assert.Equal(t, want, api.IsAuthExtraKey(k), k)
	}
}
