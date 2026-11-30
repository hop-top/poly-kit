package llm_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/ai/llm"
)

func TestMaxRetriesOf(t *testing.T) {
	n, set, err := llm.MaxRetriesOf(nil)
	require.NoError(t, err)
	assert.False(t, set, "absent means the SDK default")
	assert.Zero(t, n)

	for in, want := range map[string]int{"0": 0, "3": 3, " 5 ": 5} {
		n, set, err := llm.MaxRetriesOf(map[string]string{"max_retries": in})
		require.NoError(t, err, in)
		assert.True(t, set, in)
		assert.Equal(t, want, n, in)
	}

	for _, in := range []string{"-1", "x", "", "1.5", "99999999999999999999"} {
		_, _, err := llm.MaxRetriesOf(map[string]string{"max_retries": in})
		assert.Error(t, err, in)
	}
}

// llm.yaml max_retries reaches the provider params; the URI outranks it.
func TestLoadConfig_MaxRetries(t *testing.T) {
	isolateKeys(t)
	writeLLMConfig(t, "providers:\n  openai:\n    max_retries: 0\n")

	cfg, err := llm.LoadConfig("openai://m?api_key=k")
	require.NoError(t, err)
	assert.Equal(t, "0", cfg.Provider.Params["max_retries"])

	cfg, err = llm.LoadConfig("openai://m?api_key=k&max_retries=4")
	require.NoError(t, err)
	assert.Equal(t, "4", cfg.Provider.Params["max_retries"])

	writeLLMConfig(t, "providers:\n  openai:\n    max_retries: -2\n")
	_, err = llm.LoadConfig("openai://m?api_key=k")
	assert.ErrorContains(t, err, "max_retries")

	writeLLMConfig(t, "providers:\n  openai:\n    model: x\n")
	cfg, err = llm.LoadConfig("openai://m?api_key=k")
	require.NoError(t, err)
	_, has := cfg.Provider.Params["max_retries"]
	assert.False(t, has, "unset stays unset")
}
