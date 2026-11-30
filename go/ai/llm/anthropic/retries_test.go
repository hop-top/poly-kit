package anthropic_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/ai/llm"
	"hop.top/kit/go/ai/llm/anthropic"
)

func failingServer(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	return srv, &n
}

func newRetryAdapter(t *testing.T, base string, params map[string]string) (llm.Provider, error) {
	t.Helper()
	clearAnthropicEnv(t)
	return anthropic.New(llm.ResolvedConfig{Provider: llm.ProviderConfig{
		APIKey: "k", BaseURL: base, Model: "m", Params: params,
	}})
}

func completeWithParams(t *testing.T, base string, params map[string]string) error {
	t.Helper()
	p, err := newRetryAdapter(t, base, params)
	require.NoError(t, err)
	_, err = p.(llm.Completer).Complete(context.Background(), llm.Request{
		Messages: []llm.Message{{Role: "user", Content: "hi"}},
	})
	return err
}

func TestMaxRetries_ZeroSendsOnce(t *testing.T) {
	srv, n := failingServer(t)
	start := time.Now()
	require.Error(t, completeWithParams(t, srv.URL, map[string]string{"max_retries": "0"}))
	assert.EqualValues(t, 1, n.Load())
	assert.Less(t, time.Since(start), 400*time.Millisecond, "no retry sleep")
}

func TestMaxRetries_Count(t *testing.T) {
	srv, n := failingServer(t)
	require.Error(t, completeWithParams(t, srv.URL, map[string]string{"max_retries": "1"}))
	assert.EqualValues(t, 2, n.Load())
}

func TestMaxRetries_UnsetKeepsSDKDefault(t *testing.T) {
	srv, n := failingServer(t)
	require.Error(t, completeWithParams(t, srv.URL, nil))
	assert.EqualValues(t, 3, n.Load(), "SDK default: 2 retries")
}

func TestMaxRetries_Invalid(t *testing.T) {
	for _, v := range []string{"-1", "x", ""} {
		_, err := newRetryAdapter(t, "http://127.0.0.1:9", map[string]string{"max_retries": v})
		assert.ErrorContains(t, err, "anthropic: max_retries must be a non-negative integer", v)
	}
}
