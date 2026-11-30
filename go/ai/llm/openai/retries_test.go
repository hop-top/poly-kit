package openai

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
)

// failing serves 500 at /chat/completions and counts the requests.
func failing(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	return srv, &n
}

func callWith(t *testing.T, base string, params map[string]string) error {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := resolvedCfg("openai", base, "m")
	cfg.Provider.Params = params
	p, err := New(cfg)
	require.NoError(t, err)
	_, err = p.(llm.Completer).Complete(context.Background(), llm.Request{
		Messages: []llm.Message{{Role: "user", Content: "hi"}},
	})
	return err
}

func TestMaxRetries_ZeroSendsOnce(t *testing.T) {
	srv, n := failing(t)
	start := time.Now()
	require.Error(t, callWith(t, srv.URL, map[string]string{"max_retries": "0"}))
	assert.EqualValues(t, 1, n.Load())
	assert.Less(t, time.Since(start), 400*time.Millisecond, "no retry sleep")
}

func TestMaxRetries_Count(t *testing.T) {
	srv, n := failing(t)
	require.Error(t, callWith(t, srv.URL, map[string]string{"max_retries": "1"}))
	assert.EqualValues(t, 2, n.Load())
}

func TestMaxRetries_UnsetKeepsSDKDefault(t *testing.T) {
	srv, n := failing(t)
	require.Error(t, callWith(t, srv.URL, nil))
	assert.EqualValues(t, 3, n.Load(), "SDK default: 2 retries")
}

func TestMaxRetries_Invalid(t *testing.T) {
	for _, v := range []string{"-1", "x", ""} {
		cfg := resolvedCfg("openai", "http://127.0.0.1:9", "m")
		cfg.Provider.Params = map[string]string{"max_retries": v}
		_, err := New(cfg)
		assert.ErrorContains(t, err, "openai: max_retries must be a non-negative integer", v)
	}
}
