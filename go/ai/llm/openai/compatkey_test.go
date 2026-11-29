package openai

import (
	"context"
	"net/http"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/ai/llm"
)

const (
	hostedKey = "fake-hosted-openai-key-must-not-leak"
	compatKey = "fake-compat-server-key"
)

// authSeen serves a compatible endpoint and returns the Authorization
// header values of the one request Resolve's provider sends it.
func authSeen(t *testing.T, uri string) []string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("OPENAI_API_KEY", hostedKey)
	for _, v := range []string{llm.FallbackEnvKey, "LLM_BASE_URL", "OPENAI_BASE_URL"} {
		t.Setenv(v, "")
		require.NoError(t, os.Unsetenv(v))
	}
	var got []string
	srv := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Values("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(completionJSON("ok", "assistant", "stop")))
	})
	p, err := llm.Resolve(uri + "base_url=" + srv.URL)
	require.NoError(t, err)
	_, err = p.(llm.Completer).Complete(context.Background(), llm.Request{
		Messages: []llm.Message{{Role: "user", Content: "Hi"}},
	})
	require.NoError(t, err)
	return got
}

// An OpenAI-compatible server (vLLM, llama.cpp, LiteLLM) with its own
// key: the URI's api_key reaches it as the bearer, the hosted
// OPENAI_API_KEY does not.
func TestCompatEndpoint_ExplicitKeySent(t *testing.T) {
	got := authSeen(t, "openai://m?api_key="+compatKey+"&")
	assert.Equal(t, []string{"Bearer " + compatKey}, got)
}

// No key given for the endpoint: none is sent. The hosted key in the
// environment is for api.openai.com only.
func TestCompatEndpoint_HostedKeyNotSent(t *testing.T) {
	got := authSeen(t, "openai://m?")
	assert.Empty(t, got, "hosted OPENAI_API_KEY must not reach a custom base_url")
}

// The path a consumer takes: ApplyAPIKey, then Resolve. A URI api_key
// outranks the environment's hosted key all the way to the wire.
func TestCompatEndpoint_ApplyAPIKeyKeepsExplicitKey(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("OPENAI_API_KEY", hostedKey)
	var got []string
	srv := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Values("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(completionJSON("ok", "assistant", "stop")))
	})
	uri, err := llm.ApplyAPIKey(context.Background(), nil, "openai://m?api_key="+compatKey+"&base_url="+srv.URL)
	require.NoError(t, err)
	p, err := llm.Resolve(uri)
	require.NoError(t, err)
	_, err = p.(llm.Completer).Complete(context.Background(), llm.Request{
		Messages: []llm.Message{{Role: "user", Content: "Hi"}},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"Bearer " + compatKey}, got)
}
