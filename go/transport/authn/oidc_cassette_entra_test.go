package authn_test

import (
	"crypto/rand"
	"crypto/rsa"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/transport/authn"
)

// Entra ID's v2.0 endpoint for the consumers tenant, a fixed public tenant
// (a template issuer such as /common/ is not an issuer a token names).
// Re-record with XRR_MODE=record, as for Google.
const (
	entraIssuer = "https://login.microsoftonline.com/9188040d-6c67-4c5b-b112-36a304b66dad/v2.0"
	entraJWKS   = "https://login.microsoftonline.com/9188040d-6c67-4c5b-b112-36a304b66dad/discovery/v2.0/keys"
)

// TestCassetteOIDCDiscoveryAgainstEntra pins discovery and key-set parsing
// against Entra ID's documents, which differ from Google's: a tenant in the
// issuer path, keys carrying x5c chains and no use-less entries.
func TestCassetteOIDCDiscoveryAgainstEntra(t *testing.T) {
	client := cassetteClient(t, "entra")
	kids := recordedKids(t, client, entraJWKS)

	v, err := authn.NewOIDC(entraIssuer, authn.Remote{HTTPClient: client},
		authn.Options{Audience: []string{"11111111-2222-3333-4444-555555555555"}})
	require.NoError(t, err)

	forger, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	claims := with(valid(time.Now()), "iss", entraIssuer, "aud", "11111111-2222-3333-4444-555555555555")

	_, err = v.Verify(t.Context(), sign(t, jose.RS256, forger, kids[0], claims))
	require.ErrorIs(t, err, authn.ErrInvalidToken)
	assert.Contains(t, err.Error(), "signature verifies with no trusted key",
		"the kid resolved to one of Entra's keys, whose signature check failed")

	_, err = v.Verify(t.Context(), sign(t, jose.RS256, forger, "not-an-entra-kid", claims))
	require.ErrorIs(t, err, authn.ErrInvalidToken)
	assert.Contains(t, err.Error(), `no trusted key has kid "not-an-entra-kid"`)
}
