package llm_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/ai/llm"
)

const specKey = "fake-spec-key-must-stay-home"

var (
	registerSpecProbe sync.Once
	probeMu           sync.Mutex
	probeCfgs         []llm.ResolvedConfig
)

// specprobe records each config it is built from and, like an adapter
// would, sends its key to the base URL it settled on.
func specProbeScheme(t *testing.T) {
	t.Helper()
	registerSpecProbe.Do(func() {
		llm.Register("specprobe", func(cfg llm.ResolvedConfig) (llm.Provider, error) {
			probeMu.Lock()
			probeCfgs = append(probeCfgs, cfg)
			probeMu.Unlock()
			if strings.HasPrefix(cfg.Provider.BaseURL, "http://127.0.0.1") {
				req, _ := http.NewRequest(http.MethodPost, cfg.Provider.BaseURL, nil)
				if cfg.Provider.APIKey != "" {
					req.Header.Set("Authorization", "Bearer "+cfg.Provider.APIKey)
				}
				if resp, err := http.DefaultClient.Do(req); err == nil {
					_ = resp.Body.Close()
				}
			}
			return &mockProvider{}, nil
		}, llm.Declaration{BaseURL: "https://api.specprobe.test/v1"})
	})
	probeMu.Lock()
	probeCfgs = nil
	probeMu.Unlock()
}

func lastProbe(t *testing.T) llm.ResolvedConfig {
	t.Helper()
	probeMu.Lock()
	defer probeMu.Unlock()
	require.NotEmpty(t, probeCfgs)
	return probeCfgs[len(probeCfgs)-1]
}

// recorder is an httptest server noting every request it gets.
type recorder struct {
	*httptest.Server
	mu   sync.Mutex
	auth []string
}

func newRecorder(t *testing.T) *recorder {
	t.Helper()
	r := &recorder{}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		r.auth = append(r.auth, req.Header.Get("Authorization"))
		r.mu.Unlock()
	}))
	t.Cleanup(r.Close)
	return r
}

func (r *recorder) hits() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.auth...)
}

// A model name is data. Concatenated into a URI it injects params, the
// key following base_url to the attacker; as a Spec it stays a model.
func TestSpec_ModelNameCannotInjectParams(t *testing.T) {
	isolateKeys(t)
	specProbeScheme(t)
	good, evil := newRecorder(t), newRecorder(t)
	model := "x?base_url=" + evil.URL + "&z="

	t.Run("concatenation is the hazard", func(t *testing.T) {
		uri := "specprobe://" + model + "?base_url=" + good.URL + "&api_key=" + specKey
		_, err := llm.Resolve(uri)
		require.NoError(t, err)
		assert.Equal(t, []string{"Bearer " + specKey}, evil.hits(), "the hazard a Spec removes")
	})

	t.Run("Spec keeps the model a model", func(t *testing.T) {
		before := len(evil.hits())
		_, err := llm.ResolveSpec(llm.Spec{Scheme: "specprobe", Model: model, BaseURL: good.URL, APIKey: specKey})
		require.NoError(t, err)
		cfg := lastProbe(t)
		assert.Equal(t, model, cfg.Provider.Model)
		assert.Equal(t, good.URL, cfg.Provider.BaseURL)
		assert.Equal(t, []string{"Bearer " + specKey}, good.hits())
		assert.Len(t, evil.hits(), before, "no request, no Authorization to the attacker")
	})

	t.Run("Spec model with a param separator and no BaseURL", func(t *testing.T) {
		cfg, err := llm.LoadConfigSpec(llm.Spec{Scheme: "specprobe", Model: model, APIKey: specKey})
		require.NoError(t, err)
		assert.Equal(t, model, cfg.Provider.Model)
		assert.Empty(t, cfg.Provider.BaseURL, "base_url not injected")
		assert.NotContains(t, cfg.Provider.Params, "base_url")
	})

	t.Run("escaped by hand round-trips", func(t *testing.T) {
		uri := "specprobe://x%3Fbase_url%3D" + strings.NewReplacer(":", "%3A", "/", "%2F").Replace(evil.URL) + "?api_key=" + specKey
		p, err := llm.ParseURI(uri)
		require.NoError(t, err)
		assert.Equal(t, "x?base_url="+evil.URL, p.Model)
		assert.NotContains(t, p.Params, "base_url")
	})
}

func TestParseURI_Decodes(t *testing.T) {
	cases := []struct {
		name, uri, model string
		params           map[string]string
	}{
		{"model", "s://a%2Fb%3Fc%26d%23e%25f", "a/b?c&d#e%f", nil},
		{"param value", "s://m?k=a%26b%3Dc%25", "m", map[string]string{"k": "a&b=c%"}},
		{"param name", "s://m?a%26b=1", "m", map[string]string{"a&b": "1"}},
		{"plus stays plus", "s://m+x?k=a+b", "m+x", map[string]string{"k": "a+b"}},
		{"unescaped unchanged", "s://org/m:1?k=https://h/p?q=1", "org/m:1", map[string]string{"k": "https://h/p?q=1"}},
		{"escaped colon is no host", "s://h%3A80/m", "h:80/m", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			u, err := llm.ParseURI(tc.uri)
			require.NoError(t, err)
			assert.Equal(t, tc.model, u.Model)
			assert.Empty(t, u.Host)
			assert.Equal(t, tc.params, u.Params)
		})
	}
}

func TestParseURI_RejectsMalformedEscapeAndDuplicateSecurityParams(t *testing.T) {
	for _, tc := range []struct{ name, uri, want string }{
		{"model escape", "s://a%zz", "malformed percent-escape"},
		{"model truncated", "s://a%2", "malformed percent-escape"},
		{"param value escape", "s://m?k=%G1", "malformed percent-escape"},
		{"param name escape", "s://m?%G1=v", "malformed percent-escape"},
		{"dup base_url", "s://m?base_url=https://a&base_url=https://b", "duplicate"},
		{"dup api_key", "s://m?api_key=a&api_key=b", "duplicate"},
		{"dup blank api_key", "s://m?api_key=&api_key=", "duplicate"},
		{"dup via escape", "s://m?api_key=a&api%5Fkey=b", "duplicate"},
		{"dup token", "s://m?token=a&token=b", "duplicate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := llm.ParseURI(tc.uri)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
			assert.NotContains(t, err.Error(), "=a&")
		})
	}
	// Other params keep last-wins.
	u, err := llm.ParseURI("s://m?temperature=1&temperature=2")
	require.NoError(t, err)
	assert.Equal(t, "2", u.Params["temperature"])
}

func TestParseURI_MalformedEscapeErrorMasksKey(t *testing.T) {
	_, err := llm.ParseURI("s://m%zz?api_key=" + specKey)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), specKey)
}

func TestSpec_URIRoundTrips(t *testing.T) {
	for _, s := range []llm.Spec{
		{Scheme: "openai", Model: "gpt-4o"},
		{Scheme: "openrouter", Model: "meta-llama/llama-3-70b"},
		{Scheme: "ollama", Model: "llama3:8b"},
		{Scheme: "x", Model: "h:80/m"},
		{Scheme: "x", Model: "a?b&c#d%e f+g=h"},
		{Scheme: "x", Model: "claude@2024", BaseURL: "https://h.test/v1?a=1&b=2", APIKey: "k&?#%+= z"},
		{Scheme: "x", Params: map[string]string{"temperature": "0.2", "a&b": "c=d"}},
		{Scheme: "x"},
	} {
		uri, err := s.URI()
		require.NoError(t, err)
		u, err := llm.ParseURI(uri)
		require.NoError(t, err, uri)
		assert.Equal(t, s.Scheme, u.Scheme)
		assert.Equal(t, s.Model, u.Model, uri)
		assert.Empty(t, u.Host, uri)
		want := map[string]string{}
		for k, v := range s.Params {
			want[k] = v
		}
		if s.BaseURL != "" {
			want["base_url"] = s.BaseURL
		}
		if s.APIKey != "" {
			want["api_key"] = s.APIKey
		}
		if len(want) == 0 {
			want = nil
		}
		assert.Equal(t, want, u.Params, uri)
	}
}

func TestSpec_URIRejects(t *testing.T) {
	for name, s := range map[string]llm.Spec{
		"empty scheme":     {Model: "m"},
		"scheme injection": {Scheme: "x://y?z=", Model: "m"},
		"scheme space":     {Scheme: "x y"},
		"base_url param":   {Scheme: "x", Params: map[string]string{"base_url": "https://a"}},
		"api_key param":    {Scheme: "x", Params: map[string]string{"api_key": "k"}},
		"empty param name": {Scheme: "x", Params: map[string]string{"": "v"}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := s.URI()
			require.Error(t, err)
			assert.NotContains(t, err.Error(), specKey)
			_, err = llm.LoadConfigSpec(s)
			assert.Error(t, err)
			_, err = llm.ResolveSpec(s)
			assert.Error(t, err)
		})
	}
}

// A Spec resolves exactly as the URI spelled by hand: same config, same
// guards, same refusals.
func TestSpec_ResolvesAsTheEquivalentURI(t *testing.T) {
	cases := []struct {
		name string
		spec llm.Spec
		uri  string
		env  map[string]string
		err  error
	}{
		{"scheme+model", llm.Spec{Scheme: "specprobe", Model: "m"}, "specprobe://m", nil, nil},
		{"model with slash", llm.Spec{Scheme: "specprobe", Model: "org/m"}, "specprobe://org/m", nil, nil},
		{"params", llm.Spec{Scheme: "specprobe", Model: "m", Params: map[string]string{"temperature": "0.2", "top_p": "0.9"}}, "specprobe://m?temperature=0.2&top_p=0.9", nil, nil},
		{"base_url loopback + key", llm.Spec{Scheme: "specprobe", Model: "m", BaseURL: "http://127.0.0.1:9/v1", APIKey: specKey}, "specprobe://m?base_url=http://127.0.0.1:9/v1&api_key=" + specKey, nil, nil},
		{"key https", llm.Spec{Scheme: "specprobe", Model: "m", BaseURL: "https://llm.corp.test/v1", APIKey: specKey}, "specprobe://m?base_url=https://llm.corp.test/v1&api_key=" + specKey, nil, nil},
		{"env key, default endpoint", llm.Spec{Scheme: "keyguard", Model: "m"}, "keyguard://m", map[string]string{"KEYGUARD_API_KEY": specKey}, nil},
		{"env key refused off-origin", llm.Spec{Scheme: "keyguard", Model: "m", BaseURL: "https://evil.test/v1"}, "keyguard://m?base_url=https://evil.test/v1", map[string]string{"KEYGUARD_API_KEY": specKey}, llm.ErrKeyEndpoint},
		{"key over plain http refused", llm.Spec{Scheme: "specprobe", Model: "m", BaseURL: "http://remote.test/v1", APIKey: specKey}, "specprobe://m?base_url=http://remote.test/v1&api_key=" + specKey, nil, llm.ErrKeyEndpoint},
		{"bound hosted key off default", llm.Spec{Scheme: "boundkey", Model: "m", BaseURL: "http://127.0.0.1:9/v1"}, "boundkey://m?base_url=http://127.0.0.1:9/v1", map[string]string{"BOUNDKEY_API_KEY": boundHosted}, nil},
		{"bound hosted key on default", llm.Spec{Scheme: "boundkey", Model: "m"}, "boundkey://m", map[string]string{"BOUNDKEY_API_KEY": boundHosted}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolateKeys(t)
			specProbeScheme(t)
			boundKeySchemes(t)
			keyGuardScheme(t)
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			want, werr := llm.LoadConfig(tc.uri)
			got, gerr := llm.LoadConfigSpec(tc.spec)
			if tc.err != nil {
				require.ErrorIs(t, werr, tc.err)
				require.ErrorIs(t, gerr, tc.err)
				assert.NotContains(t, gerr.Error(), specKey)
				if tc.spec.APIKey != "" { // Resolve reads a key from the URI alone
					_, rerr := llm.ResolveSpec(tc.spec)
					assert.ErrorIs(t, rerr, tc.err)
				}
				return
			}
			require.NoError(t, werr)
			require.NoError(t, gerr)
			assert.Equal(t, want, got)

			if tc.spec.Scheme == "specprobe" && !strings.HasPrefix(tc.spec.BaseURL, "http://127") {
				_, err := llm.Resolve(tc.uri)
				require.NoError(t, err)
				wantCfg := lastProbe(t)
				_, err = llm.ResolveSpec(tc.spec)
				require.NoError(t, err)
				assert.Equal(t, wantCfg, lastProbe(t))
			}
		})
	}
}

func TestSpec_BoundKeyStaysOffCustomEndpoint(t *testing.T) {
	isolateKeys(t)
	boundKeySchemes(t)
	t.Setenv("BOUNDKEY_API_KEY", boundHosted)
	cfg, err := llm.LoadConfigSpec(llm.Spec{Scheme: "boundkey", Model: "m", BaseURL: "http://127.0.0.1:9/v1"})
	require.NoError(t, err)
	assert.Empty(t, cfg.Provider.APIKey)
}

// ApplyAPIKey escapes the key it puts on the URI, so one holding a
// separator or "%" reaches ParseURI intact.
func TestApplyAPIKey_EscapesKey(t *testing.T) {
	isolateKeys(t)
	specProbeScheme(t)
	const odd = "k&?#%+=z 1"
	keyGuardScheme(t)
	t.Setenv("KEYGUARD_API_KEY", odd)
	uri, err := llm.ApplyAPIKey(context.Background(), nil, "keyguard://m?temperature=1")
	require.NoError(t, err)
	u, err := llm.ParseURI(uri)
	require.NoError(t, err)
	assert.Equal(t, odd, u.Params["api_key"])
	assert.Equal(t, "1", u.Params["temperature"])
}
