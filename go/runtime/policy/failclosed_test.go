package policy_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/runtime/bus"
	"hop.top/kit/go/runtime/policy"
	"hop.top/kit/go/runtime/policy/withcel"
)

const adminOnlyYAML = `policies:
  - name: admin-only
    on: kit.runtime.entity.pre_validated
    when: 'principal.role == "admin"'
    effect: allow
    otherwise: deny
    message: admin only
`

// noMatchYAML has a rule on a different topic, so nothing matches
// pre_validated: absent the resolver-error check the event is allowed.
const noMatchYAML = `policies:
  - name: other-topic
    on: kit.runtime.entity.pre_persisted
    when: 'principal.role == "admin"'
    effect: allow
    otherwise: deny
`

func fire(t *testing.T, eng *policy.Engine, ctx context.Context) error {
	t.Helper()
	return eng.OnEntityChange(ctx, bus.NewEvent("kit.runtime.entity.pre_validated", "test", map[string]any{}))
}

func TestFailClosed_EnvRoleIgnoredByDefault(t *testing.T) {
	t.Setenv("KIT_POLICY_ROLE", "admin")
	t.Setenv("USER", "mallory")
	cfg, err := policy.ParseConfig([]byte(adminOnlyYAML))
	require.NoError(t, err)
	eng, err := withcel.New(cfg)
	require.NoError(t, err)

	err = fire(t, eng, context.Background())
	var denied *policy.PolicyDeniedError
	require.ErrorAs(t, err, &denied, "env role must not satisfy principal.role == admin")

	got := policy.DefaultPrincipalResolver(context.Background())
	assert.Equal(t, "", got.Role)
	assert.Equal(t, "", got.ID)
	assert.Equal(t, "none", got.Source)
}

func TestFailClosed_EnvOptIn(t *testing.T) {
	t.Setenv("KIT_POLICY_ROLE", "admin")
	t.Setenv("USER", "alice")
	cfg, err := policy.ParseConfig([]byte(adminOnlyYAML))
	require.NoError(t, err)
	eng, err := withcel.New(cfg, policy.WithEnvPrincipal())
	require.NoError(t, err)
	require.NoError(t, fire(t, eng, context.Background()))

	// ctx principal still wins over env.
	ctx := context.WithValue(context.Background(), policy.ContextPrincipalKey,
		policy.Principal{ID: "bob", Role: "user"})
	var denied *policy.PolicyDeniedError
	require.ErrorAs(t, fire(t, eng, ctx), &denied)
}

func TestFailClosed_EnvOptInSourceIsEnv(t *testing.T) {
	t.Setenv("KIT_POLICY_ROLE", "lead")
	t.Setenv("USER", "alice")
	cfg, err := policy.ParseConfig([]byte(`policies:
  - name: src
    on: kit.runtime.entity.pre_validated
    when: 'principal.source == "env"'
    effect: allow
    otherwise: deny
`))
	require.NoError(t, err)
	eng, err := withcel.New(cfg, policy.WithEnvPrincipal())
	require.NoError(t, err)
	require.NoError(t, fire(t, eng, context.Background()))
}

func TestFailClosed_EnvOptInRefusedInServerMode(t *testing.T) {
	cfg, err := policy.ParseConfig([]byte(adminOnlyYAML))
	require.NoError(t, err)
	for _, opts := range [][]policy.EngineOption{
		{policy.WithEnvPrincipal(), policy.WithServerMode()},
		{policy.WithServerMode(), policy.WithEnvPrincipal()},
	} {
		_, err = withcel.New(cfg, opts...)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "server mode")
	}
	// Server mode alone is fine.
	_, err = withcel.New(cfg, policy.WithServerMode())
	require.NoError(t, err)
}

func TestFailClosed_ResolverErrorDenies(t *testing.T) {
	// No rule matches the topic: without the error check this allows.
	cfg, err := policy.ParseConfig([]byte(noMatchYAML))
	require.NoError(t, err)
	eng, err := withcel.New(cfg, policy.WithPrincipalResolver(
		func(context.Context) policy.Principal {
			return policy.Principal{ID: "u", Role: "admin", Source: "ctx", Err: errors.New("membership lookup down")}
		}))
	require.NoError(t, err)

	err = fire(t, eng, context.Background())
	var denied *policy.PolicyDeniedError
	require.ErrorAs(t, err, &denied)
	assert.Equal(t, policy.ReasonPrincipalResolution, denied.PolicyName)
	assert.Contains(t, denied.Message, "membership lookup down")
	assert.Equal(t, policy.DecisionDeny, denied.Decision)
}

func TestFailClosed_ResolverPanicDenies(t *testing.T) {
	cfg, err := policy.ParseConfig([]byte(noMatchYAML))
	require.NoError(t, err)
	eng, err := withcel.New(cfg, policy.WithPrincipalResolver(
		func(context.Context) policy.Principal { panic("boom") }))
	require.NoError(t, err)

	var denied *policy.PolicyDeniedError
	require.ErrorAs(t, fire(t, eng, context.Background()), &denied)
	assert.Equal(t, policy.ReasonPrincipalResolution, denied.PolicyName)
}

func TestFailClosed_ResolverErrorFromCtxDenies(t *testing.T) {
	cfg, err := policy.ParseConfig([]byte(noMatchYAML))
	require.NoError(t, err)
	eng, err := withcel.New(cfg)
	require.NoError(t, err)
	ctx := context.WithValue(context.Background(), policy.ContextPrincipalKey,
		policy.Principal{ID: "u", Role: "admin", Err: errors.New("bad")})
	var denied *policy.PolicyDeniedError
	require.ErrorAs(t, fire(t, eng, ctx), &denied)
}

func TestFailClosed_NoErrorStillAllowsUnmatched(t *testing.T) {
	cfg, err := policy.ParseConfig([]byte(noMatchYAML))
	require.NoError(t, err)
	eng, err := withcel.New(cfg)
	require.NoError(t, err)
	require.NoError(t, fire(t, eng, context.Background()))
}
