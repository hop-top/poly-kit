package ollama_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/ai/llm"
	llmerrors "hop.top/kit/go/ai/llm/errors"
	"hop.top/kit/go/ai/llm/ollama"
)

func completeDoneReason(t *testing.T, reason string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m := map[string]any{
			"message": map[string]string{"role": "assistant", "content": "cut"},
			"done":    true,
		}
		if reason != "" {
			m["done_reason"] = reason
		}
		writeJSON(w, m)
	}))
	defer srv.Close()
	resp, err := mustNew(t, srv.URL, "llama3").(llm.Completer).Complete(
		context.Background(), llm.Request{Messages: []llm.Message{{Role: "user", Content: "hi"}}})
	require.NoError(t, err)
	return resp.FinishReason
}

func TestComplete_FinishReason(t *testing.T) {
	assert.Equal(t, "length", completeDoneReason(t, "length"))
	assert.Equal(t, "stop", completeDoneReason(t, "stop"))
	assert.Equal(t, "stop", completeDoneReason(t, ""), "old daemon sends none")
	assert.Equal(t, "load", completeDoneReason(t, "load"))
}

func errFor(t *testing.T, status int, body, key string) error {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	p, err := ollama.New(llm.ResolvedConfig{Provider: llm.ProviderConfig{
		BaseURL: srv.URL, Model: "llama3", APIKey: key}})
	require.NoError(t, err)
	_, err = p.(llm.Completer).Complete(context.Background(),
		llm.Request{Messages: []llm.Message{{Role: "user", Content: "hi"}}})
	require.Error(t, err)
	return err
}

func TestCheckStatus_ErrorBodyKeptAndTypesIntact(t *testing.T) {
	err := errFor(t, 401, `{"error":"invalid token xyz"}`, "")
	var auth *llmerrors.ErrAuth
	require.ErrorAs(t, err, &auth)
	assert.Contains(t, err.Error(), "invalid token xyz")

	err = errFor(t, 403, `{"error":"no access"}`, "")
	var pd *llmerrors.ErrPermissionDenied
	require.ErrorAs(t, err, &pd)
	assert.Contains(t, err.Error(), "no access")

	err = errFor(t, 404, `{"error":"model \"nope\" not found, try pulling it"}`, "")
	var me *llmerrors.ErrModel
	require.ErrorAs(t, err, &me)
	assert.Contains(t, err.Error(), "try pulling it")

	err = errFor(t, 500, `{"error":"llama runner crashed"}`, "")
	var he *llmerrors.HTTPStatusError
	require.ErrorAs(t, err, &he)
	assert.Equal(t, 500, he.StatusCode)
	assert.Contains(t, err.Error(), "llama runner crashed")
	assert.True(t, llmerrors.IsFallbackable(err))

	err = errFor(t, 429, `{"error":"slow down"}`, "")
	var rl *llmerrors.ErrRateLimit
	require.ErrorAs(t, err, &rl)
	assert.Contains(t, err.Error(), "slow down")

	err = errFor(t, 400, `{"error":"bad option"}`, "")
	assert.Contains(t, err.Error(), "bad option")
	err = errFor(t, 500, `plain text failure`, "")
	assert.Contains(t, err.Error(), "plain text failure")
}

func TestCheckStatus_ErrorBodyBounded(t *testing.T) {
	err := errFor(t, 500, strings.Repeat("A", 1<<20), "")
	assert.Less(t, len(err.Error()), 8<<10)
}

func TestCheckStatus_ErrorBodyDoesNotLeakAPIKey(t *testing.T) {
	const key = "fake-ollama-key-must-not-leak"
	for _, st := range []int{401, 403, 404, 429, 500, 400} {
		err := errFor(t, st, `{"error":"bad key `+key+`"}`, key)
		assert.NotContains(t, err.Error(), key, "status %d", st)
	}
}
