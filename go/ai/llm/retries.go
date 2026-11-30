package llm

import (
	"fmt"
	"strconv"
	"strings"
)

// MaxRetriesParam is the provider param (URI ?max_retries=N, llm.yaml
// max_retries) setting how often an SDK-backed adapter retries a failed
// request. 0 sends each request once.
const MaxRetriesParam = "max_retries"

// MaxRetriesOf reads [MaxRetriesParam] from provider params. set is
// false when absent: the adapter keeps its SDK's default. A value that
// is not a non-negative integer is an error.
func MaxRetriesOf(params map[string]string) (n int, set bool, err error) {
	v, ok := params[MaxRetriesParam]
	if !ok {
		return 0, false, nil
	}
	n, err = strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n < 0 {
		return 0, false, fmt.Errorf("%s must be a non-negative integer, got %q", MaxRetriesParam, v)
	}
	return n, true, nil
}

// blockMaxRetries returns a llm.yaml block's max_retries as a param
// value; ok is false when the block sets none.
func blockMaxRetries(extra map[string]any) (string, bool) {
	v, ok := extra[MaxRetriesParam]
	if !ok || v == nil {
		return "", false
	}
	return fmt.Sprint(v), true
}
