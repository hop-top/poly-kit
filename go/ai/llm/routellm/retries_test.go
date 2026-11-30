package routellm

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"hop.top/kit/go/ai/llm"
)

// max_retries reaches the inner openai adapter: a bad value fails New.
func TestNew_MaxRetriesForwarded(t *testing.T) {
	t.Setenv("ROUTELLM_BASE_URL", "")
	_, err := New(llm.ResolvedConfig{
		URI: llm.URI{Scheme: "routellm", Model: "mf:0.5"},
		Provider: llm.ProviderConfig{
			Model: "mf:0.5", BaseURL: "http://127.0.0.1:9",
			Params: map[string]string{"max_retries": "-1"},
		},
		Hermetic: true,
	})
	assert.ErrorContains(t, err, "max_retries must be a non-negative integer")
}
