package llm_test

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/ai/llm"
)

const (
	boundHosted = "fake-bound-hosted-key-must-not-leak"
	boundOwn    = "fake-bound-endpoint-key"
)

var registerBound sync.Once

// boundkey keeps its hosted key (BOUNDKEY_API_KEY, LLM_API_KEY) for its
// default endpoint; plainkey, declared alike but not bound, does not.
func boundKeySchemes(t *testing.T) {
	t.Helper()
	registerBound.Do(func() {
		llm.Register("boundkey", func(llm.ResolvedConfig) (llm.Provider, error) {
			return &mockProvider{}, nil
		}, llm.Declaration{BaseURL: "https://api.boundkey.test/v1", KeyBoundToDefault: true})
		llm.Register("plainkey", func(llm.ResolvedConfig) (llm.Provider, error) {
			return &mockProvider{}, nil
		}, llm.Declaration{BaseURL: "https://api.plainkey.test/v1"})
	})
}

func boundSetup(t *testing.T, yaml string) {
	t.Helper()
	isolateKeys(t)
	boundKeySchemes(t)
	if yaml != "" {
		writeLLMConfig(t, yaml)
	}
	t.Setenv("BOUNDKEY_API_KEY", boundHosted)
	t.Setenv("PLAINKEY_API_KEY", boundHosted)
	t.Setenv("MY_COMPAT_KEY", boundOwn)
}

// A bound scheme's hosted key goes to its default endpoint only; a
// custom endpoint, loopback included, gets only an explicit key.
func TestBoundKey_HostedKeyOnlyOnDefaultEndpoint(t *testing.T) {
	cases := []struct {
		name, yaml, envBase, uri string
		want                     string // "" = no key
	}{
		{name: "no endpoint", uri: "boundkey://m", want: boundHosted},
		{name: "default as base_url", uri: "boundkey://m?base_url=https://api.boundkey.test/v1", want: boundHosted},
		{name: "same origin, other path", uri: "boundkey://m?base_url=https://API.boundkey.test:443/other", want: boundHosted},
		{name: "LLM_BASE_URL same origin", envBase: "https://api.boundkey.test", uri: "boundkey://m", want: boundHosted},
		{name: "llm.yaml base_url same origin", yaml: "providers:\n  boundkey:\n    base_url: https://api.boundkey.test/v1\n", uri: "boundkey://m", want: boundHosted},

		{name: "URI base_url loopback", uri: "boundkey://m?base_url=http://127.0.0.1:9/v1"},
		{name: "URI host loopback", uri: "boundkey://localhost:8000/m"},
		{name: "LLM_BASE_URL loopback", envBase: "http://127.0.0.1:9/v1", uri: "boundkey://m"},
		{name: "llm.yaml base_url loopback", yaml: "providers:\n  boundkey:\n    base_url: http://127.0.0.1:9/v1\n", uri: "boundkey://m"},
		{name: "llm.yaml base_url remote", yaml: "providers:\n  boundkey:\n    base_url: https://llm.corp.test/v1\n", uri: "boundkey://m"},
		{name: "URI base_url remote https", uri: "boundkey://m?base_url=https://llm.corp.test/v1"},

		{name: "api_key_env on custom endpoint", yaml: "providers:\n  boundkey:\n    api_key_env: MY_COMPAT_KEY\n", uri: "boundkey://m?base_url=http://127.0.0.1:9/v1", want: boundOwn},
		{name: "llm.yaml api_key on custom endpoint", yaml: "providers:\n  boundkey:\n    api_key: " + boundOwn + "\n", uri: "boundkey://m?base_url=http://127.0.0.1:9/v1", want: boundOwn},

		{name: "non-bound scheme, loopback base_url", uri: "plainkey://m?base_url=http://127.0.0.1:9/v1", want: boundHosted},
		{name: "non-bound scheme, LLM_BASE_URL", envBase: "http://127.0.0.1:9/v1", uri: "plainkey://m", want: boundHosted},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			boundSetup(t, tc.yaml)
			if tc.envBase != "" {
				t.Setenv("LLM_BASE_URL", tc.envBase)
			}
			t.Setenv(llm.FallbackEnvKey, boundHosted)

			cfg, err := llm.LoadConfig(tc.uri)
			require.NoError(t, err, "no key for a custom endpoint is no error")
			assert.Equal(t, tc.want, cfg.Provider.APIKey)

			got, err := llm.ApplyAPIKey(context.Background(), nil, tc.uri)
			require.NoError(t, err)
			if tc.want == "" {
				assert.Equal(t, tc.uri, got)
			} else {
				assert.Contains(t, got, "api_key="+tc.want)
			}
			assert.NotContains(t, got, boundHosted+"&")
		})
	}
}

// A key in the URI itself outranks everything on a custom endpoint.
func TestBoundKey_URIKeyOnCustomEndpoint(t *testing.T) {
	boundSetup(t, "")
	uri := "boundkey://m?api_key=" + boundOwn + "&base_url=http://127.0.0.1:9/v1"
	got, err := llm.ApplyAPIKey(context.Background(), nil, uri)
	require.NoError(t, err)
	assert.Equal(t, uri, got)
	cfg, err := llm.LoadConfig(uri)
	require.NoError(t, err)
	assert.Equal(t, boundOwn, cfg.Provider.APIKey)
}
