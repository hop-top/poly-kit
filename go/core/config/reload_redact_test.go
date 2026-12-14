package config_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"hop.top/kit/go/core/config"
)

// secretCfg mixes reloadable and immutable fields, some of them secret.
// Only the fields tagged ",public" may show their values in events.
type secretCfg struct {
	Region   string   `yaml:"region"`
	DBPass   string   `yaml:"db_pass"`
	APIKey   string   `yaml:"api_key" reload:"true"`
	LogLevel string   `yaml:"log_level" reload:"true,public"`
	Limits   limitCfg `yaml:"limits" reload:"true,public"`
	Tuning   tuneCfg  `yaml:"tuning" reload:"true"`
}

type limitCfg struct {
	Rate int `yaml:"rate"`
}

type tuneCfg struct {
	Workers int    `yaml:"workers" reload:",public"`
	Token   string `yaml:"token"`
}

func writeSecretYAML(t *testing.T, dir string, c secretCfg) string {
	t.Helper()
	path := filepath.Join(dir, "config.yaml")
	body := "region: " + c.Region + "\n" +
		"db_pass: " + c.DBPass + "\n" +
		"api_key: " + c.APIKey + "\n" +
		"log_level: " + c.LogLevel + "\n" +
		"limits:\n  rate: " + itoa(c.Limits.Rate) + "\n" +
		"tuning:\n  workers: " + itoa(c.Tuning.Workers) + "\n" +
		"  token: " + c.Tuning.Token + "\n"
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	return path
}

func baseSecretCfg() secretCfg {
	return secretCfg{
		Region:   "eu-west",
		DBPass:   "old-db-pass-value",
		APIKey:   "old-api-key-value",
		LogLevel: "info",
		Limits:   limitCfg{Rate: 10},
		Tuning:   tuneCfg{Workers: 2, Token: "old-tuning-token"},
	}
}

func newSecretReloadable(
	t *testing.T, c secretCfg, extra ...config.ReloadOption,
) (*config.Reloadable[secretCfg], *recordingPublisher, string, config.Options) {
	t.Helper()
	dir := t.TempDir()
	path := writeSecretYAML(t, dir, c)
	opts := config.Options{ProjectConfigPath: path}
	var loaded secretCfg
	require.NoError(t, config.Load(&loaded, opts))
	pub := &recordingPublisher{}
	options := append([]config.ReloadOption{config.WithReloadPublisher(pub)}, extra...)
	return mustNew(t, &loaded, opts, options...), pub, dir, opts
}

func payloadJSON(t *testing.T, p any) string {
	t.Helper()
	b, err := json.Marshal(p)
	require.NoError(t, err)
	return string(b)
}

func TestReload_ReloadedEventOmitsValuesByDefault(t *testing.T) {
	initial := baseSecretCfg()
	r, pub, dir, opts := newSecretReloadable(t, initial)

	updated := initial
	updated.APIKey = "new-api-key-value"
	updated.LogLevel = "debug"
	updated.Limits.Rate = 20
	updated.Tuning = tuneCfg{Workers: 4, Token: "new-tuning-token"}
	writeSecretYAML(t, dir, updated)
	require.NoError(t, r.Reload(opts))

	events := waitForEvent(t, pub, string(config.DefaultReloadTopics.Reloaded), 1)
	p, ok := events[0].Payload.(config.ReloadedPayload)
	require.True(t, ok, "want ReloadedPayload, got %T", events[0].Payload)

	assert.Equal(t,
		[]string{"api_key", "limits.rate", "log_level", "tuning.token", "tuning.workers"},
		p.Changed)
	assert.Equal(t, map[string]config.FieldDiff{
		"log_level":      {From: "info", To: "debug"},
		"limits.rate":    {From: 10, To: 20},
		"tuning.workers": {From: 2, To: 4},
	}, p.Values)

	js := payloadJSON(t, p)
	for _, v := range []string{
		"old-api-key-value", "new-api-key-value", "old-tuning-token", "new-tuning-token",
	} {
		assert.NotContains(t, js, v)
	}
}

func TestReload_NoOpReloadReportsEmptyChanged(t *testing.T) {
	r, pub, _, opts := newSecretReloadable(t, baseSecretCfg())
	require.NoError(t, r.Reload(opts))

	events := waitForEvent(t, pub, string(config.DefaultReloadTopics.Reloaded), 1)
	p := events[0].Payload.(config.ReloadedPayload)
	assert.NotNil(t, p.Changed)
	assert.Empty(t, p.Changed)
	assert.Empty(t, p.Values)
	assert.Contains(t, payloadJSON(t, p), `"changed":[]`)
}

func TestReload_VetoEventCarriesPathsNotValues(t *testing.T) {
	initial := baseSecretCfg()
	r, pub, dir, opts := newSecretReloadable(t, initial)

	updated := initial
	updated.DBPass = "new-db-pass-value"
	updated.APIKey = "new-api-key-value"
	updated.LogLevel = "debug"
	writeSecretYAML(t, dir, updated)

	err := r.Reload(opts)
	var imm *config.ErrImmutableChanged
	require.True(t, errors.As(err, &imm), "want ErrImmutableChanged, got %v", err)
	assert.Equal(t, []string{"db_pass"}, imm.Paths)
	for _, v := range []string{"old-db-pass-value", "new-db-pass-value", "new-api-key-value"} {
		assert.NotContains(t, err.Error(), v)
	}

	events := waitForEvent(t, pub, string(config.DefaultReloadTopics.ReloadFailed), 1)
	p, ok := events[0].Payload.(config.ReloadFailedPayload)
	require.True(t, ok)
	assert.Equal(t, config.ReloadFailReasonImmutableChanged, p.Reason)
	assert.Equal(t, []string{"db_pass"}, p.Offending)

	js := payloadJSON(t, p)
	for _, v := range []string{
		"old-db-pass-value", "new-db-pass-value",
		"old-api-key-value", "new-api-key-value", `"info"`, `"debug"`,
	} {
		assert.NotContains(t, js, v)
	}
}

func TestReload_ValidateRejectsCandidate(t *testing.T) {
	initial := baseSecretCfg()
	errBadLevel := errors.New("log_level not allowed")
	var seen atomic.Value
	validate := func(c *secretCfg) error {
		seen.Store(c.LogLevel)
		if c.LogLevel == "bogus" {
			return errBadLevel
		}
		return nil
	}
	r, pub, dir, opts := newSecretReloadable(t, initial, config.WithReloadValidate(validate))
	pre := r.Snapshot()

	updated := initial
	updated.LogLevel = "bogus"
	updated.APIKey = "new-api-key-value"
	writeSecretYAML(t, dir, updated)
	newOpts := opts
	newOpts.ExtraConfigPaths = []string{filepath.Join(dir, "config.yaml")}

	err := r.Reload(newOpts)
	require.Error(t, err)
	assert.ErrorIs(t, err, errBadLevel)
	assert.Equal(t, "bogus", seen.Load(), "validator sees the candidate")
	assert.Same(t, pre, r.Snapshot(), "old snapshot stays")
	assert.Empty(t, r.Options().ExtraConfigPaths, "old options stay")

	events := waitForEvent(t, pub, string(config.DefaultReloadTopics.ReloadFailed), 1)
	p, ok := events[0].Payload.(config.ReloadFailedPayload)
	require.True(t, ok)
	assert.Equal(t, config.ReloadFailReasonValidationError, p.Reason)
	assert.Empty(t, p.Offending)
	assert.Equal(t, "config reload: validation failed", p.Error)
	js := payloadJSON(t, p)
	assert.NotContains(t, js, "new-api-key-value")
	assert.NotContains(t, js, "old-api-key-value")
	assert.Empty(t, pub.topicEvents(string(config.DefaultReloadTopics.Reloaded)))
}

func TestReload_ValidateAcceptsCandidate(t *testing.T) {
	initial := baseSecretCfg()
	var calls atomic.Int32
	r, _, dir, opts := newSecretReloadable(t, initial,
		config.WithReloadValidate(func(*secretCfg) error { calls.Add(1); return nil }))

	updated := initial
	updated.LogLevel = "debug"
	writeSecretYAML(t, dir, updated)
	require.NoError(t, r.Reload(opts))
	assert.Equal(t, "debug", r.Snapshot().LogLevel)
	assert.Equal(t, int32(2), calls.Load(), "initial snapshot, then the candidate")
}

func TestReload_ValidateRunsBeforeImmutableCompare(t *testing.T) {
	initial := baseSecretCfg()
	var calls atomic.Int32
	errRegion := errors.New("region rejected")
	r, _, dir, opts := newSecretReloadable(t, initial,
		config.WithReloadValidate(func(c *secretCfg) error {
			calls.Add(1)
			if c.LogLevel == "bogus" {
				return errRegion
			}
			return nil
		}))

	updated := initial
	updated.Region = "us-east"
	writeSecretYAML(t, dir, updated)
	require.ErrorIs(t, r.Reload(opts), &config.ErrImmutableChanged{})
	assert.Equal(t, int32(2), calls.Load(), "initial snapshot, then the candidate before the veto")

	updated.LogLevel = "bogus"
	writeSecretYAML(t, dir, updated)
	err := r.Reload(opts)
	require.ErrorIs(t, err, errRegion, "validation error wins over the immutable veto")
	var imm *config.ErrImmutableChanged
	assert.False(t, errors.As(err, &imm))
}

func TestWithReloadValidate_TypeMismatchPanics(t *testing.T) {
	var loaded secretCfg
	assert.PanicsWithValue(t,
		"config.New: WithReloadValidate validator is func(*config_test.reloadCfg) error, "+
			"want func(*config_test.secretCfg) error",
		func() {
			config.New(&loaded, config.Options{},
				config.WithReloadValidate(func(*reloadCfg) error { return nil }))
		})
}

func TestWithReloadValidate_NilIsNoOp(t *testing.T) {
	var loaded secretCfg
	var fn func(*secretCfg) error
	assert.NotPanics(t, func() {
		config.New(&loaded, config.Options{}, config.WithReloadValidate(fn))
	})
}

func (p *recordingPublisher) topicEvents(topic string) []capturedReloadEvent {
	var out []capturedReloadEvent
	for _, e := range p.snapshot() {
		if e.Topic == topic {
			out = append(out, e)
		}
	}
	return out
}

// portCfg has an int field, so a string there fails to decode and the
// decoder's error quotes (part of) the value.
type portCfg struct {
	Port  int    `yaml:"port"`
	Level string `yaml:"level" reload:"true"`
}

// noValueSecrets are config values no redaction pattern would catch.
var noValueSecrets = []string{
	"hunter2SecretPw",
	"pw7Kq9x",
	"postgres://app:s3cr3tPw@db:5432/app",
	"0123456789abcdef0123456789abcdef",
}

// assertNoSecret fails when the failure event shows secret, or the first
// characters a decoder keeps of a long value.
func assertNoSecret(t *testing.T, p config.ReloadFailedPayload, secret string) {
	t.Helper()
	p.SourcePaths = nil // temp paths are not config values
	js := payloadJSON(t, p)
	assert.NotContains(t, js, secret)
	if len(secret) > 7 {
		assert.NotContains(t, js, secret[:7])
	}
}

func reloadPortCfg(
	t *testing.T, opts config.Options, extra ...config.ReloadOption,
) (*config.Reloadable[portCfg], *recordingPublisher) {
	t.Helper()
	var loaded portCfg
	require.NoError(t, config.Load(&loaded, opts))
	pub := &recordingPublisher{}
	options := append([]config.ReloadOption{config.WithReloadPublisher(pub)}, extra...)
	return mustNew(t, &loaded, opts, options...), pub
}

func TestReload_FailureEventsCarryNoCauseText(t *testing.T) {
	for _, secret := range noValueSecrets {
		t.Run("file/"+secret[:4], func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.yaml")
			require.NoError(t, os.WriteFile(path, []byte("port: 1\nlevel: info\n"), 0o600))
			opts := config.Options{ProjectConfigPath: path}
			r, pub := reloadPortCfg(t, opts)

			require.NoError(t, os.WriteFile(path, []byte("port: "+secret+"\n"), 0o600))
			require.Error(t, r.Reload(opts))
			p := waitForEvent(t, pub, string(config.DefaultReloadTopics.ReloadFailed), 1)[0].
				Payload.(config.ReloadFailedPayload)
			assert.Equal(t, config.ReloadFailReasonLoadError, p.Reason)
			assert.Equal(t, "config reload: load failed", p.Error)
			assertNoSecret(t, p, secret)
		})
		t.Run("override/"+secret[:4], func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.yaml")
			require.NoError(t, os.WriteFile(path, []byte("port: 1\n"), 0o600))
			opts := config.Options{ProjectConfigPath: path}
			r, pub := reloadPortCfg(t, opts)

			bad := opts
			bad.Overrides = map[string]any{"port": secret}
			require.Error(t, r.Reload(bad))
			p := waitForEvent(t, pub, string(config.DefaultReloadTopics.ReloadFailed), 1)[0].
				Payload.(config.ReloadFailedPayload)
			assert.Equal(t, "config reload: load failed", p.Error)
			assertNoSecret(t, p, secret)
		})
		t.Run("validator/"+secret[:4], func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.yaml")
			require.NoError(t, os.WriteFile(path, []byte("level: info\n"), 0o600))
			opts := config.Options{ProjectConfigPath: path}
			r, pub := reloadPortCfg(t, opts, config.WithReloadValidate(func(c *portCfg) error {
				if c.Level == "bad" {
					return errors.New("rejected " + secret)
				}
				return nil
			}))

			require.NoError(t, os.WriteFile(path, []byte("level: bad\n"), 0o600))
			err := r.Reload(opts)
			require.Error(t, err)
			assert.Contains(t, err.Error(), secret, "the returned error keeps its text")
			p := waitForEvent(t, pub, string(config.DefaultReloadTopics.ReloadFailed), 1)[0].
				Payload.(config.ReloadFailedPayload)
			assert.Equal(t, "config reload: validation failed", p.Error)
			assertNoSecret(t, p, secret)
		})
	}
}

func TestNew_ValidatesInitialSnapshot(t *testing.T) {
	errBad := errors.New("initial rejected")
	loaded := baseSecretCfg()
	r, err := config.New(&loaded, config.Options{},
		config.WithReloadValidate(func(*secretCfg) error { return errBad }))
	assert.Nil(t, r)
	require.ErrorIs(t, err, errBad)
	assert.Contains(t, err.Error(), "config: validate initial snapshot: ")
}

func TestWithReloadValidate_TypedNilMismatchPanics(t *testing.T) {
	var loaded secretCfg
	var fn func(*reloadCfg) error
	assert.PanicsWithValue(t,
		"config.New: WithReloadValidate validator is func(*config_test.reloadCfg) error, "+
			"want func(*config_test.secretCfg) error",
		func() { _, _ = config.New(&loaded, config.Options{}, config.WithReloadValidate(fn)) })
}

func TestWithReloadValidate_NilClearsEarlier(t *testing.T) {
	loaded := baseSecretCfg()
	var fn func(*secretCfg) error
	r, err := config.New(&loaded, config.Options{},
		config.WithReloadValidate(func(*secretCfg) error { return errors.New("no") }),
		config.WithReloadValidate(fn))
	require.NoError(t, err)
	require.NotNil(t, r)
}

// privacyCfg: Public is a public reloadable branch with one private
// leaf; Frozen is an immutable struct tagged public whose reloadable
// child is therefore public; Hidden is private under a public branch,
// with a child that opts back in.
type privacyCfg struct {
	Public publicBranch `yaml:"public" reload:"true,public"`
	Frozen frozenBranch `yaml:"frozen" reload:",public"`
}

type publicBranch struct {
	Level  string       `yaml:"level"`
	Secret string       `yaml:"secret" reload:",private"`
	Hidden hiddenBranch `yaml:"hidden" reload:",private"`
}

type hiddenBranch struct {
	Token string `yaml:"token"`
	Shown string `yaml:"shown" reload:",public"`
}

type frozenBranch struct {
	Region string `yaml:"region"`
	Level  string `yaml:"level" reload:"true"`
}

func writePrivacyYAML(t *testing.T, path, v string) {
	t.Helper()
	body := "public:\n  level: l" + v + "\n  secret: s" + v +
		"\n  hidden:\n    token: t" + v + "\n    shown: w" + v +
		"\nfrozen:\n  region: eu\n  level: f" + v + "\n"
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
}

func TestReload_PrivateOptsOutUnderPublicBranch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	writePrivacyYAML(t, path, "1")
	opts := config.Options{ProjectConfigPath: path}
	var loaded privacyCfg
	require.NoError(t, config.Load(&loaded, opts))
	pub := &recordingPublisher{}
	r := mustNew(t, &loaded, opts, config.WithReloadPublisher(pub))

	writePrivacyYAML(t, path, "2")
	require.NoError(t, r.Reload(opts))
	p := waitForEvent(t, pub, string(config.DefaultReloadTopics.Reloaded), 1)[0].
		Payload.(config.ReloadedPayload)
	assert.Equal(t, []string{
		"frozen.level", "public.hidden.shown", "public.hidden.token",
		"public.level", "public.secret",
	}, p.Changed)
	assert.Equal(t, map[string]config.FieldDiff{
		"frozen.level":        {From: "f1", To: "f2"},
		"public.hidden.shown": {From: "w1", To: "w2"},
		"public.level":        {From: "l1", To: "l2"},
	}, p.Values)
}
